---
id: supervisor-passes
kind: guide
title: The supervisor's maintenance pass, and its checks
covers:
    - internal/cli/reconcilemaintenance.go
    - internal/maintain
    - internal/releasecut
    - internal/runstate/releasecut.go
    - internal/cli/release.go
    - internal/maincheck
    - internal/forgecheck
    - internal/cli/forgecheck.go
    - internal/cli/mergecheck.go
    - internal/gitworktree/mergecheck.go
    - internal/orchestrator/trackershare.go
    - internal/runstate/trackermerge.go
checked_at: 4623f8889600829d92dfd079cac049f459b66805
built: built
parent: supervisor
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-07T20:12:31Z
    reason: moved out of docs/operations.md into the guides folder, the third piece of splitting the operations guide by reader; the text is moved as it was, with only its relative links fixed for the new folder and this opening paragraph added
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T20:04:53.310465Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5714, for document-5714.1 under the automatic approval policy
---
# The supervisor's maintenance pass, and its checks

Part of: supervisor

This guide is for someone reading what the supervisor's maintenance pass and its checks did. It answers what each step of the maintenance pass does and what it records; how a release the Lead Product Manager decided is cut, by you or by the pass; what three failed passes in a row tell the roles; how the supervisor runs the checks on main and reads the forge on schedules of its own; how the harness confirms that what a pull request landed is what was reviewed and checked; and how, with team mode on, the tracker is merged between machines.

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

Each pass takes eighteen steps, in this order, and each is recorded:

- **provider** — whether the provider is answering, read from the product's
  [outage record](waiting-out-a-provider-or-network.md#waiting-out-a-provider-nobody-can-reach). While it stands,
  the supervisor restarts nothing it would choose to restart: no part is moved
  onto a deployed build, no requested restart is carried out, and the
  supervisor does not take a build up itself. A restart cannot renew a login or
  bring a network back, and it can kill a process that is waiting one of them
  out; once the old job restarted the watch 158 times over an expired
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
  [one run record that will not read](clearing-up-after-interrupted-runs.md#one-run-record-that-will-not-read).
- **reconcile** — [`yoyo reconcile`](recovering-interrupted-runs.md), run from the
  supervisor's own binary: it settles what interrupted runs left behind,
  converges the checkout and the worktrees, clearing any
  [registration a run never finished writing](git-maintenance-and-a-diverged-target.md#a-registration-a-run-never-finished-writing),
  and takes the
  [stall reading](why-work-is-not-starting.md#when-nothing-happened-at-all). The pull requests waiting
  for a person to merge them are not read here but by
  [the forge check](#the-supervisors-forge-check). It runs beside the
  supervisor's looks at the parts rather than holding them up, and is marked
  as the pass's so it is not [counted as a hand step](steps-only-you-can-take.md#counting-your-hand-steps).
  A clean-up of one finished run — settling what it left, removing its
  checkout folder or branch, or telling its item that its escalation ended —
  that fails the same way on three passes in a row (the same refusal, whatever
  process number or identifier it names) is handed to the development manager
  in one warning report, and from then on is tried once a day, or at once when
  its run or item changes or the harness moves to a new build, rather than on
  every pass. A success clears it and says so on the item, and so does finding,
  before trying it, that its run no longer holds the finding. A refusal still
  recorded on an ended run whose item is closed, which no step of the pass
  tries any more, is counted the same way as it stands, so it too is handed
  on after three passes rather than named on status for ever. The development
  manager decides about one handed to her with a `triage` action naming its
  run and her reason: `retry-cleanup` has the next pass try it, and
  `stop-cleanup` has the harness never try it again and takes the run off the
  leftovers of finished work; the stop is recorded saying what it leaves in
  place, such as the run's checkout folder or the item not being told its
  escalation ended, with the refusal the run's record keeps. The count, and her decisions, are kept
  in `maintenance-tasks.json` in the product's state directory
  ([the design](../designs/clearing-leftovers-of-finished-work.md), section 2),
  and each pass's `yoyo reconcile` output names what it handed on, put off, or
  cleared. Until such a clean-up succeeds or she stops it, its run's entry is
  the development manager's, naming her two decisions. On the dashboard such a
  run, and a finished run's entry on a closed
  item, is listed under *Cleanup after finished work*, which opens closed and is
  never counted as stalled.
- **scratch** — the scratch folders runs were given under the repository's
  `.git` directory before each run's scratch moved to
  `scratch/<run id>/` in the state directory
  ([the ruling](../decisions/developer-run-scratch-outside-git.md)), removed for
  every run that has ended. A link inside one is removed as a link, and what it
  points at is left alone. A folder whose run is still going, which includes
  every run holding a developer slot, is left, and so is one whose run has no
  record or a record that will not read, because nothing shows that run ended.
  The step names every folder it removed and every one it left with why, and
  the supervisor's log keeps the whole list. Nothing makes a folder under
  `.git` any more, so after the first pass on a build that carries the move
  the step finds nothing and says so, unless it left a folder for a run still
  going, which the first pass after that run ends removes.
  The same step removes the shared Go build cache an earlier build kept at
  `yoyodyne/go-build` under the repository's `.git` directory, before it moved
  to `cache/go-build/` in the state directory
  ([the decision](../decisions/shared-build-cache-outside-git.md)), and says
  how large it was. It is left, with the reason named, while anything may
  still point at it: a run still going whose record says another build
  started it or last worked it, or says no build at all; any run still going,
  where the supervisor's own build records no revision; `GOCACHE` in the
  environment the supervisor was started with; or `GOCACHE` in the Go
  command's settings file (`go env -w`). A link there is removed as a link.
  Once it is gone the step says nothing more about it.
- **leftovers** — every process that started with a run's identifier
  (`YOYODYNE_RUN_ID`), for any run of this product, stopped where nothing holds
  that run, so none of its sessions or checks is going; the processes of a run
  still at work are left alone, and an identifier no run of this product has,
  such as another product's run, is never touched
  ([the design](../designs/stopping-what-a-run-started.md)). The step also says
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
- **`temporary-folders`** — removes each check's own folder under `yoyodyne/`
  in the harness's temporary folder once its run or check is not going, and
  each Go build folder there and in Claude Code's session temporary folder
  unchanged for `execution.temp_leftover_age_hours` (24 by default). It says
  what it removed, the space freed, and what it left with why
  ([how each is judged](configuration/check-environment.md#what-a-check-leaves-in-its-temporary-folder)).
- **`build-cache`** — the build cache folder the harness names for every run, held
  under `execution.build_cache_limit_gib`, 40 GiB by default
  ([the design](../designs/shared-build-cache-size.md)). Over the limit, files are
  removed oldest last change first until the folder is at 80% of it, and the
  step says the size before and after, how many files were removed, and when. A
  file changed in the last two hours is never removed, so a folder can still be
  over its limit after a trim; the development manager is then warned, at most
  once a day. Where an hour passes without this step, because the pass is off,
  runs less often, or ran long, the supervisor takes a trim of its own and
  records it in `yoyo sweeps` under the name `build-cache`.
- **`disk`** — what the factory holds of the disk: the run checkouts, the
  scratch folders, the run temporary folders, the tracker's store, and the
  build cache's size from its latest trim, each recorded with when it was
  measured. It measures at most once an hour, and a folder that takes over 30
  seconds is recorded as at least what was found, saying so. `yoyo status` and
  the health check say these figures when the disk with least free space is
  under `execution.disk_low_free_gib`, with that disk's local Time Machine
  snapshots where the machine has `tmutil`
  ([the design](../designs/low-disk-space.md)).
- **cleanup** — the work tracker's store in the primary checkout
  cleaned up with `bd gc --skip-decay`, which bd never does on its own. Every
  tracker call opens the whole store, so one nobody cleans up makes every call
  slower and every wait behind bd's lock longer: the primary checkout's had
  grown to 885 MB, and a cleaned copy answered reads one and a half to five
  times faster ([the diagnosis](../history/diagnoses/yoyodyne-6u7-tracker-timeouts.md)).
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
  again until the next cleanup is due. Cleanups recorded by earlier builds
  counted the items before the cleanup as well; where one of those found an item
  missing after it, every pass fails saying so and starts no cleanup, looks for
  the missing items again one by one each time a cleanup is due, at most once a
  cleanup interval, and cleanups resume on their own once every one of them is
  back in the store.
- **measure** — the work tracker's store copied and measured on the
  copy, to check it against the limit
  [the design on keeping the store small](../designs/tracker-store-size.md)
  holds it to: listing open items and listing ready items each within ten
  seconds, and the store within
  `services.maintenance.tracker_limits.store_megabytes` on disk (1024 MB by
  default). While no other process has
  the store open, the pass copies the store directory under the product's state
  in `tracker-store-measurement-copy/`, and keeps the copy only if no file in
  the store changed while it was copied. On the copy it runs the cleanup above
  (`bd gc --skip-decay --force`). Before it and after it, it
  measures the copy's size, times a listing of open items, a listing of ready
  items, and a read of one item, and takes a full export, compared record by
  record with the export before it. What the cleanup took back is leftover
  data no history reaches. It runs neither `bd compact` nor `bd flatten`: they
  were measured to give back no space, and the store's history is dropped by
  the rebuild in the **shrink** step instead. Measurements recorded before
  those two were dropped still read, with the stages after them. Every bd command is
  run in the copy's directory with `BEADS_DIR` naming the copy, so none of them
  reaches the live store, which is only read to be copied; the copy is removed
  when the measurement ends.
  Once the copy as it is has been measured, and before the cleanup runs on it, the pass copies it again into `server-copy/` beside it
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
  [a tracker that does not answer a listing](waiting-out-a-network-or-tracker.md#a-tracker-that-does-not-answer-a-listing). The first measurement is taken at the first pass
  after this step lands, and the next a week after the last one that finished,
  or a day after the last that failed. While it runs, which can take a while
  on a large store and is bounded at two hours, the pass waits for it.
  Each measurement is recorded under the product's state in
  `tracker-store-measurements/`, and its figures are said in full on the step
  in `yoyo sweeps`. Each also records whether the listings of open and ready
  items as the store was finished within ten seconds, and for how many
  measurements in a row they have; a measurement that could not time them is
  passed over. Once they have for two in a row, the step says the
  120-second wait on every tracker read may be revisited. Each also records
  the store's size as it was against its size limit, and says it in capitals
  where it is past. Listings past their limit, or a live store past its size,
  make the store due a rebuild at the **shrink** step of the same pass. A store in use, or one written to while it was copied, is a
  skip, and the next pass tries again. A measurement whose export changed after
  a stage — an item or a note that is different, missing, or added — or one of
  whose commands failed, is a failure of the pass, naming what changed or what
  bd said.
- **shrink** — the live tracker store rebuilt from its own export, as
  [the design on keeping the store small](../designs/tracker-store-size.md)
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
  Its checks take the better part of an hour, so the cut runs beside the passes
  rather than inside one: a pass starts it, the passes taken meanwhile say it
  is under way, and the pass that finds it finished records what it came to.
  While one is under way the supervisor takes up no deployed build.

The pass writes no tracker status of its own. `yoyo reconcile` writes
settlements, each one recorded with a note on its item. The release step reads
the tracker to find a decided release and writes only notes, appended to that
release's own item. Nothing here runs `bd update --status`, so there is none
for anybody to miss, which is what an operator's script
beside the old job once did to four items in a day. And the scheduler is never
stopped by it: a watch session takes a deployed build up itself, between the
runs it hosts, under [`execution.redeploy_drain_limit`](restarting-into-a-deployed-build.md),
exactly as it does with no supervisor at all. The old job's bounce-when-idle
step, which cancelled a live run, is not carried.

Every pass is a record in the sweep log beside the recurring tasks', under the
name `maintenance`, and [`yoyo sweeps`](reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found)
shows it as the supervisor's own, one line per step, with a step that was
skipped or failed in capitals and saying why:

```text
2026-09-29 10:00 PDT  maintenance (the supervisor's own pass, no role woken)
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
records the tag and the commit it names. A release whose run left it parked
in the ordinary words a run uses when its developer or reviewer called the
landing evidence, beginning "yoyodyne run `<run>` landed evidence for this
item …" or "… landed a change its independent reviewer approved as
evidence …", is read the same way: its notes landed, and what it waits on is
its tag. A release the Lead Product Manager parks for any other reason, and
one a run parked because it was raised or its claim could not be read,
carries its own reason instead and is left alone.

**Only an item that passes the release test owes a tag.** The test is the
whole of how the harness knows a release: the item is unfinished, its title
begins `Cut <version>` or `Cut release <version>`, such as `Cut v0.9.0: …`,
and the Lead Product Manager admitted it. An item titled `Release v0.8.0: …`,
or one titled as a release that another role admitted, closes on landing as
ordinary work and no tag is cut for it. So the test is asked wherever that
would otherwise go unsaid (`internal/releasecut/recognise.go`):

- **At admission.** A creation whose title opens by releasing a version in
  another form, or a release title a role other than the Lead Product Manager
  is admitting, is refused with the title and origin a release needs, and
  nothing is written. A creation that only reads like a release, because it is
  labelled `release` or its description asks for a version to be cut, is
  admitted and the role is told no tag would be cut for it. An update that
  retitles an item is judged the same way, and only a title is refused, since
  no update can change who admitted the item.
- **In what the run is shown.** The developer and the reviewer of a release, or
  of an item that reads like one, are told whether the harness owes its tag,
  and the reviewer is told that a summary promising a tag nobody owes is
  untrue.
- **On the item when it lands.** An item that reads like a release and fails
  the test has a line beginning "No release tag is owed for this item" written
  in its run's notes before it closes, naming which part of the test it failed
  and the title and origin it would have needed.

**Under `human`** the cut is yours, exactly as
[cutting a release](developing-yoyo/cutting-a-release.md#cutting-a-release) describes:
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
   the notes' digest, the checks that passed, and which process cut;
6. writes an annotated tag on the named commit under the harness's own
   identity (`Yoyodyne Harness`), pushes the tag alone to `execution.remote`,
   and reads
   origin back to confirm it holds the tag on that commit;
7. records the push on the release item, in a note naming the commit, the
   checks, and the readiness verdict, and on the pass, and files a `warning` so
   the channel says it. Where the run that landed the notes left the item open
   for its tag, the next pass closes it, recording the tag and its commit;
   otherwise the Lead Product Manager closes it on that note.

The tag push is what [the release workflow](../../.github/workflows/release.yml)
publishes from, so the archives that ship are built by the workflow from the
tagged commit. The archives the release build makes in the cut's worktree only prove
the build works, and they are removed with the worktree. The release page's
text is the notes: the tagged commit's tree has none, or an earlier draft that
names another commit or none, so the workflow reads them from `main` with
[`scripts/release-body.sh`](../../scripts/release-body.sh),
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
  the fix to the release step that reads them from `main`, would publish
  a release with no notes: the cut is refused before the walkthrough,
  `make check` or the release build runs, and handed back the same way, saying
  so, and the notes have to name a later commit. A cut already recorded
  for such a commit and not yet tagged is dropped, and the next pass starts
  afresh.
- **Act on a parked release item.** While the Lead Product Manager has the
  release item parked, the step runs none of the release checks, writes no tag, finishes no cut
  recorded for it, and writes no note or report on it; the pass's own record
  says it is parked, who parked it, why, and that it waits until she releases
  it from parking. Once she does, the next pass takes it up.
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
| no tag here or on origin, and origin's default branch still holds the recorded commit with the notes there still naming it | writes the tag, pushes it, and confirms it, without running the checks again |
| no tag here or on origin, and the notes on origin's default branch now name another commit, or none, or the branch no longer holds the recorded one | marks the intent stale; the pass after starts a fresh cut and runs every check again |
| the tag here on the recorded commit, not on origin | pushes it and confirms it |
| origin holding the tag on the recorded commit | adopts it as pushed: the earlier push landed |
| the tag, here or on origin, on any other commit | holds the release for the Lead Product Manager to choose a new version, with a note and a `warning`; nothing is moved or deleted |
| origin not answering | tries again on the next pass, counted; the third pass that cannot confirm the tag holds the release for the Lead Product Manager the same way |

A release held this way is not cut again under that version.

**The manual alternative stays.** Set `approvals.releases` back to `human`, or
leave it there, and `make release` is the cut. A tag you push by hand is
seen by the next pass, which then leaves that version alone.

#### A pushed release tag that was never published

A tag is only half a release: the release workflow, `.github/workflows/release.yml`,
builds the archives and creates the release page from it, and until it does
the install script and the download page go on giving the version before. So
on every pass, under `human` and `automatic` alike, and for a tag a person
pushed as much as one the harness pushed, the release step asks GitHub which
release tags have no published release. It does this only where the
repository has that workflow file.

- **Which tags.** Every tag on origin shaped `vMAJOR.MINOR.PATCH` that is newer
  than the newest version with a published release (one that is not a draft),
  newest first, at most five on one pass. Older tags are never looked at.
- **When one counts.** A tag with no published release counts as unpublished
  when its newest release workflow run has ended without publishing, whatever
  way it ended; when that run has gone on for two hours without ending; or
  when GitHub holds no release run for it and two hours have passed since the
  tag was made. A run still going inside two hours is left alone. The two
  hours is held in code (`releasecut.UnpublishedAfter`).
- **What the harness does by itself.** Where the run was cancelled, ran past
  its time limit, or is stuck past two hours, and it was the run's first
  attempt, the harness asks GitHub to run it again, cancelling it first if it
  has not ended. GitHub's own attempt number keeps that to once for each tag.
  It never deletes, moves or pushes a tag because of this, and never creates a
  release page. While you have paused the harness it asks GitHub for nothing
  and still shows the tag.
- **Who acts next.** The harness, while its one run again is due or going. The
  Lead Product Manager where the run failed, where the run again also ended
  without publishing, or where GitHub holds no run: she decides on a
  replacement version, admitting the workflow's fix first where the workflow
  is what is broken. You, only where GitHub refused the run again because the
  harness's token may not run workflows on the repository
  (`repository-setting`): give the token that permission, and the next pass
  runs the workflow again.
- **Where it is shown.** What the step found is kept on the release step of
  the pass's own record, and `yoyo status` and the dashboard show one entry
  for each tag, labelled `release not published`, naming the tag, when it was
  pushed, how its release run ended, what the install script still gives, and
  what the harness asked of GitHub. One warning report is filed when a tag
  first counts as unpublished, addressed to the Lead Product Manager where she
  is the one to act, and again when who acts next changes.
- **How it clears.** It is worked out again on every pass, so it clears by
  itself once the release is published, once the tag is no longer on origin,
  or once a newer version has a published release. One note says so, and why.
  A pass on which GitHub did not answer decides nothing about a tag, and the
  entry keeps what the last answered pass said.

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
and files under .yoyodyne/roles/. An operator flag or ordinary repair prose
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
machine ([the checks run on main](configuration/where-checks-run.md#the-checks-run-on-main)).
`yoyo status` says when the branch last passed them on a
run's first try. A
check that fails has its failing tests run once more on the same commit. A test
that passes then fails only when the machine is busy: the run counts as passed
but not as clean, so the last clean commit later reports name stays the last one
that passed on its first try, and a warning names the test as failing under load with both results;
where the same test did that in another run within seven days, the report is
critical and names both occasions, the last commit that passed on its first
try and the commits between. A test
that fails again, a failure whose output names no test, or a second run that
could not be made, files a critical report saying which happened, naming the commit, both runs' failing tests, the last commit that passed
on its first try and the commits between. Either way the next run waits for the branch to move. A run that could not run files a
warning and is tried again ten minutes later. While a run is under way, the supervisor
waits for it to finish before it moves onto a new build.
For a project that lists `main_forge_checks`, the supervisor also reads the
forge's result for those checks on the branch's head every ten minutes instead
of running them here, and `yoyo status` shows a line for each source in use
([reading the forge's result instead](configuration/where-checks-run.md#reading-the-forges-result-instead)).
[The checks run on main](configuration/where-checks-run.md#the-checks-run-on-main) has the rest.

### The supervisor's forge check

Beside the maintenance pass, and apart from it, the supervisor checks the forge
on a schedule of its own: every `execution.forge_check_interval`, five minutes
by default, for a project whose `approvals.publishing` is `automatic`. Each
check is one [`yoyo forge-check`](configuration/publishing.md#publishing-through-pull-requests)
run from the supervisor's own binary. It reads every pull request waiting for a
person to merge it, and settles one that merged or closed, brings one the
target branch has moved past up to date, and reads the reviews and comments
left on the rest. For a project that sets `execution.upstream_branch`, it also
reads every pull request into the team's branch recorded with
`yoyo pull-request track`, and closes, gives back, or adds items as that pull
request merged, closed, or still carries them, and puts what people asked for on
one still open on the development manager's list without starting anything
([waiting for the team's branch](configuration/watching-and-waiting.md#waiting-for-the-teams-branch)).
`yoyo reconcile` no longer reads these, so a maintenance pass that is slow, or
keeps failing at one of its steps, never delays the check: a
check falls due every interval whether a pass is under way or not.

Only one check reads at a time. A check that starts a repair round or an update
hosts that run itself, after saying it has finished reading, and the next check
starts on time while it does. A check that cannot reach the forge, or whose
tracker write does not go through, changes nothing it could not finish, says so
in the supervisor's log, and leaves it for the next check, which reads the same
change and acts on it again without writing a second note. Neither stops a run
or holds back other work.

A check, like a maintenance pass's `yoyo reconcile`, is given fifteen minutes,
the runs it hosts included. At that limit it is asked to stop, and killed only
if it has not ended a little over two minutes later. Asked, it ends the
developer session of each run it is hosting and puts the run down for a
restart, with its branch, worktree and session kept, and a watching
`yoyo work` session takes the run up again. A session left running by a check
or pass that was killed anyway is ended by whichever process next takes its run
up, and the run goes on from there. Run `yoyo forge-check` yourself to check the forge
now; it is safe to run beside the supervisor's own checks.

### Confirming what a pull request landed

The target branch does not require a pull request to be up to date with it, so
GitHub can merge a change onto a base nobody checked. After every landing through
a pull request the harness reads the merge commit and checks two things: that its
first parent is the base the change was checked and reviewed on, and that the
merge's files are exactly the reviewed change applied to that first parent. Where
the merge landed on the recorded base, that is the change's own files, with the
same content. Where the target had moved, a file that both the change and the
target's newer commits edited holds both edits after a faithful merge, so it is
named only where the merge left it otherwise than applying the change there
would, and a change that does not apply cleanly to the first parent is said to
conflict with it. For a merge queue candidate the base is the one the queue recorded; for a run's own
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
.beads/yoyodyne-exported-versions.lock, up to 32 for each item. The check only
reads the shared export: it commits and pushes nothing, so another machine sees
this machine's changes only once a commit that carries the export lands on the
target branch. A check that cannot reach the remote or the tracker changes nothing
and says so, and the next check tries again.

With team mode off none of this runs. A hold left from when team mode was on ends
at the next forge check or `yoyo reconcile`, and `keep_version` is refused.
