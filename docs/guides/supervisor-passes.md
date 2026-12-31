---
id: supervisor-passes
kind: guide
title: The supervisor's maintenance pass, and its checks
covers:
    - internal/cli/reconcilemaintenance.go
    - internal/maintain
    - internal/maincheck
    - internal/forgecheck
    - internal/cli/forgecheck.go
    - internal/cli/mergecheck.go
    - internal/gitworktree/mergecheck.go
    - internal/orchestrator/trackershare.go
    - internal/runstate/trackermerge.go
checked_at: d48cfca3667eb3122816e869bdc99aee97b0ae70
built: built
parent: supervisor
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-27T04:44:19.16736Z
    reason: 'Document tree piece 1 (yoyodyne-0i1dw): the release-cuts correction the Lead Product Manager listed. At main dff7c7da this section said the release step writes only notes and that the pass writes no tracker status of its own, but internal/releasecut/owed.go lines 91-112 close a release item held open only for its tag once origin holds it, as the supervisor part and the release-cuts guide both say. The release step''s entry and the paragraph on status now say so in the part''s words, and three uses of an unregistered word for how often the pass runs are put in plain words. Every other line of the section is unchanged.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-27T04:44:19.16736Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7284, for document-7284.1 under the automatic approval policy
---
# The supervisor's maintenance pass, and its checks

Part of: overview > supervisor

This guide is for someone reading what the supervisor's maintenance pass and its checks did. It answers what each step of the maintenance pass does and what it records; how a release the Lead Product Manager decided is cut, by you or by the pass; what three failed passes in a row tell the roles; how the supervisor runs the checks on main and reads the forge on schedules of its own; how the harness confirms that what a pull request landed is what was reviewed and checked; and how, with team mode on, the tracker is merged between machines.

### The supervisor's maintenance pass

The maintenance part of the services section is the supervisor's own periodic
pass rather than a process it starts. It is what the operator's hand-rolled
maintenance job did every ten minutes, taken by the resident instead, as often
as the configuration sets:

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

Each pass takes twenty-one steps, in this order, and each is recorded:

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
  supervisor's looks at the parts rather than holding them up. While the
  state is being moved to the new home it is not run, and the step is skipped
  saying so. It is marked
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
- **`temporary-folders`** — what checks left in temporary folders
  ([what goes](configuration/check-environment.md#what-a-check-leaves-in-its-temporary-folder)).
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
- **`launch-agent`** — the product's login launch agent written again where
  it is missing or stale, never loaded, and recorded in `launch-agent.json`
  ([starting and stopping](starting-and-stopping.md)).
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
- **`item-moves`** — every unfinished work item's state compared with the one
  the last pass read, to see that each item moved only as
  [the list of moves](dashboard-backlog-delivery-and-document-pages.md) says it
  may. The states an item's runs show it passed through in between are taken into
  account. For a move the list does not have, the step begins `MOVES THE LIST
  DOES NOT HAVE`, and files one report for the architect, naming both states, the
  item and the time. Another item making the same move adds no report until that
  one is handled. The states are kept in `work-item-states.json` in the product's
  state folder. When that file is lost or cannot be read, one comparison is
  missed and nothing else happens.
- **`sandbox`** — the live checks of the installed Claude Code's sandbox
  ([the design](../designs/live-sandbox-checks.md)): that a developer and a
  reviewer session start, and that a developer can read outside its worktree,
  can write in its repository's Git directory and not beside it, has `mktemp`
  land in its scratch folder (on macOS), and cannot write the install cache. Each
  is a real session on the lightest model, in a throwaway repository removed
  afterwards, judged by what the session did. They are taken when none are
  recorded, when the installed version changes, and once the last are a day old;
  otherwise the step is skipped, saying when they are next due. While spending is
  paused it is skipped too, and a round that could not be taken, such as one
  where nobody is logged in, is a failed step tried again an hour later. While
  the state is being moved to the new home the step is skipped, saying so. A
  failing check stops no run, and is reported to the development manager once for
  each version and set of failing checks. To read the last result, `yoyo status`
  says on the maintenance line when the checks were last taken, on which version
  and how many passed, and `yoyo sweeps --task maintenance --json` carries each
  check's name, outcome and line in the step's `sandbox_reading`. What the
  sessions cost is in the cost log under `sandbox-check`.
- **rebuild** — what the supervisor's rebuilder last came to. It builds the
  binary on its own thirty-second look when the branch lands something the
  binary is made of and the day has room for its move (above), so a deploy
  has a build to take up; a landing kept meanwhile is said in the line
  `yoyo status` shows: which landing, since when, and why.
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
  to be a person's where it is `human`, the default. Under either setting the
  step also closes a release item that the run landing its notes left open
  only for its tag, once origin holds that tag.
  [Cutting a decided release](#cutting-a-decided-release) is the whole of it.
  Its checks take the better part of an hour, so the cut runs beside the passes
  rather than inside one: a pass starts it, the passes taken meanwhile say it
  is under way, and the pass that finds it finished records what it came to.
  While one is under way the supervisor takes up no deployed build. None is
  started while the state is being moved to the new home; the step is skipped,
  saying so, and the first pass after the move starts one.

The pass changes a work item's status in one case only. `yoyo reconcile` writes
settlements, each one recorded with a note on its item. The release step reads
the tracker to find a decided release and appends notes to that release's own
item. It also closes a release item that the run landing its notes left open
only for its tag, once origin holds that tag, and the close records the tag and
the commit it names (`internal/releasecut/owed.go`). It changes the status of
no other item, and nothing here runs `bd update --status`, which is what an
operator's script beside the old job once did to four items in a day. And the
scheduler is never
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
carries the failures as its problem and on the claim that keeps its schedule,
so a pass that runs and achieves nothing is findable rather than quiet. Its
schedule is kept under the same claim a recurring task's is, so two supervisors
cannot take one pass twice, and a recurring task may not be named `maintenance`, `build-cache`,
or `build-cache-warning`. A product whose maintenance part is off gets none of
this but the build cache trim, which the supervisor then takes by itself every
hour: `yoyo reconcile` is yours to schedule, and the supervisor stays on the build it was started from until it
is restarted.

#### Cutting a decided release

This has its own guide now. [Cutting a decided release](release-cuts-and-unpublished-tags.md#cutting-a-decided-release) says how a release the Lead Product Manager decided is cut: by you where `approvals.releases` is `human`, the default, and by the release step of this pass where it is `automatic`. [A pushed release tag that was never published](release-cuts-and-unpublished-tags.md#a-pushed-release-tag-that-was-never-published) says what the release step does about a tag on origin that GitHub never published.

#### A pushed release tag that was never published

This has its own guide now. [A pushed release tag that was never published](release-cuts-and-unpublished-tags.md#a-pushed-release-tag-that-was-never-published) says which tags the release step looks at, when one counts as unpublished, what the harness does about it by itself, who acts next, where it is shown, and how it clears.

##### Retiring the hand-rolled scripts, and maintenance passes that keep failing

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
read by its last block and is not a failure either. A held conversation, or a
scheduled pass whose time never came, neither counts nor clears; missed
scheduled times and provider waits do not count as failed executions.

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
waits for it to finish before it moves onto a new build. While the state is
being moved to the new home, no run starts and the forge's result is not read;
both stay due and start once the move has ended.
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
