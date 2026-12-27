---
id: running-the-dashboard
kind: guide
title: 'Running the dashboard: starting it, its token, and what it serves'
covers:
    - internal/cli/dashboard.go
    - internal/dashboard/server.go
    - internal/dashboard/snapshot.go
    - internal/dashboard/token.go
    - internal/readmodel/delivery.go
    - internal/readmodel/backlogitems.go
    - internal/runstate/trackerlisting.go
    - internal/dashboard/chartlib.go
    - internal/dashboard/assets/backlog.js
    - internal/dashboard/assets/backlog-count.js
    - internal/dashboard/assets/delivery.js
    - internal/dashboard/assets/delivery-figures.js
    - internal/dashboard/assets/documents.js
    - internal/dashboard/assets/document.js
    - internal/readmodel/designdocuments.go
    - internal/readmodel/documenttree.go
    - internal/cli/dashboardchild.go
    - internal/cli/dashboardaccess.go
    - internal/dashboard/readiness.go
    - internal/dashboard/listen_shared.go
    - internal/runstate/dashboard.go
    - internal/runstate/supervision.go
    - internal/runstate/configreaders.go
    - internal/runstate/tolerantread.go
    - internal/runstate/refusedrecord.go
checked_at: 21558e0c04510e962f2f71cd9f675116edb7f481
built: built
parent: dashboard
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-16T15:03:05.249539Z
    reason: 'Merging the designs into one per subject (yoyodyne-lssw.3): the link to the observability and dashboard design, which is being retired, now points at the ''How it runs'' section of the single dashboard design, and ''The Slack sink'' becomes ''The Slack service''. The sentence on where a stored token is kept is reworded so it no longer looks like a credential to the masking: ''A token from the keychain or file source that services.dashboard.token names is never written there''. That replaces the line the last run published damaged. Nothing else in the section changes.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-16T15:03:05.249539Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6293, for document-6293.1 under the automatic approval policy
---
# Running the dashboard: starting it, its token, and what it serves

Part of: overview > dashboard

This guide is for an operator who wants to watch the harness from a browser on this machine, or read its answers from a script. It answers how to start `yoyo dashboard` by hand or let the product start it, where its token comes from and whether it outlives a restart, what each JSON answer at `/api/standing`, `/api/summary`, `/api/throughput`, `/api/spend`, `/api/accomplishment`, `/api/delivery`, `/api/items/<work-item-id>`, `/api/program-managers/<agent>`, and `/api/backlog` carries, and how old a served reading may be and why, and then what [the backlog page](#the-backlog-page), [the delivery page](#the-delivery-page), and [the Design Documents page](#the-design-documents-page) draw from them. Then it says how [the dashboard runs under the product](#the-dashboard-under-the-product): how the supervisor starts it and moves it onto each new build, where its token is kept, what it applies while it runs, and what `yoyo status` says of it. The main page it draws is described in [reading the dashboard page](reading-the-dashboard-page.md#what-the-page-presents).

## Watching from a browser: the dashboard

`yoyo dashboard` serves what `yoyo status` reads — [the
summary](reading-where-things-stand.md#where-things-stand-in-five-answers-the-summary), the four lines, the
capacity state carried under them, what the harness is spending, and what
landed — to a browser on this machine, as one page of nine sections opening
with what waits on you and then the summary, with the reports not yet handled,
the merge queues, your interventions, the MCP calls, and the intake queries shown in their places
only where there are any, and keeps serving it until you stop it. With
[`services.dashboard.hide_summary`](configuration/configuration-services.md#services) set, the page
leaves the summary out:

```sh
./bin/yoyo dashboard              # a port the operating system chooses
./bin/yoyo dashboard --port 8765  # one you can bookmark
```

The configuration's [`services.dashboard`](configuration/configuration-services.md#services) entry
declares the dashboard as a part of the product — its port, the address it
binds, the hosts a request may name, and where a supplied token comes from.
With the entry enabled, [`yoyo start`](starting-and-stopping.md)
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
it is also in …/services/dashboard-yoyodyne/token while this dashboard runs, and `yoyo dashboard token` prints it
mason approves, declines, and asks from the page with their own token, read from the file …/services/secrets/yoyo-dashboard.yoyodyne.mason and not printed
who it accepts is read again every 10s, so a person bound or a token stored, changed, or removed is applied without a restart
```

It also writes the token to the token file described below, except while the
product's own dashboard is running, whose token the file then keeps; it says
so in place of the last line.

The line before the last is one per person who [binds a token of their
own](reading-the-dashboard-page.md#deciding-from-the-page); with nobody bound it says the page reads only
and refuses every approve, decline, and ask.

**A configured token outlives a restart.** Set `services.dashboard.token` to
`keychain` or `file` and the command reads the token from the store the
setting names — for `keychain` the file
`<state root>/services/secrets/yoyo-dashboard.<product id>`, named as its login
keychain entry was in earlier builds, and for `file` the file
`<state root>/services/dashboard-<product id>/dashboard.token` — and serves under it, so a restart serves under the same token and nobody is
handed a fresh one to paste. It prints where the token was read from and never
the value:

```text
dashboard for yoyodyne serving at http://127.0.0.1:8765/
the token was read from the file …/services/secrets/yoyo-dashboard.yoyodyne, as services.dashboard.token names, and is not printed
the page asks for the token and keeps it in this browser's local storage for the dashboard's address, shared by its tabs and windows; a tool sends it as `Authorization: Bearer <token>` to /api/standing, /api/summary?since=today or ?since=week, /api/throughput, /api/spend, /api/backlog, /api/delivery, /api/accomplishment, /api/documents, /api/items/<work-item-id>, /api/program-managers/<agent>, and /api/session, and a person's own token posts the operator's approve, decline, and ask to /api/acts/decide and /api/acts/ask
it outlives a restart: a restarted dashboard reads the same one; stop with ctrl-c
```

A store that does not hold the token refuses to start, before anything is
bound, with the command that stores it — the same one
[`yoyo doctor`](setting-up.md#checking-the-installation) prints under `service:dashboard`:
`(umask 077 && mkdir -p …/services/secrets && cat > …/yoyo-dashboard.<product id>)`
for `keychain`, where you paste the token and press Control-D, and
`(umask 077 && mkdir -p …) && (umask 077 && openssl rand -hex 32 > …/dashboard.token)` for
`file`. A file others can read is refused. A stored token is accepted from the
bearer header alone, exactly as a generated one is. Both sources work on every
platform; a token earlier builds kept in the login keychain is moved into its
file by the product's next start.

Open the URL, paste the token into the page, and the page shows where the
harness stands and asks again every ten seconds. Between those readings the
dashboard keeps what it already read of the run records, the record of
recurring passes, the cost log, the reports and what became of them, the
record of watch sessions, the docket, and what each run of a named epic cost.
It reads again only a file that changed since, and of a log that only grows,
only the lines added, so each reading is as current as the files are while
costing about a second of one processor rather than half a minute. The same
answers are served as
JSON to anything that sends the token as a bearer header: at `/api/standing`,
the `standing` object `yoyo status --json` carries, from the same derivation,
so the page and the terminal cannot disagree about a number; at
`/api/summary?since=today` or `?since=week`, the `summary` object `yoyo status
--json` carries, made from the three readings here rather than read again; at
`/api/throughput`, what landed over today and the last seven days, counted from
the run records `yoyo status` derives each run's outcome from; and at
`/api/spend`, what the harness spent over the last twenty-four hours and the
last seven local days, with a line for each of the last thirty local days,
priced by the same reading `yoyo status --spend 30` prints. What a finished
stream spent is read from its log once and kept beside the logs, under
`spend-index` in the product's state directory, a log with lines whose cost
could not be read included, with how many there were, so it is still shown as
"at least"; a later reading opens only the kept spend of the streams that spent
inside the thirty days or the rolling day, and the rolling day and the days
around it come off the same pass. A conversation or side thread still going is
read on from where the last reading stopped, which is kept there too, so only
what it wrote since is read. The spend ledger's lines of the last five weeks,
and every line charged to a branch review, are kept there as well
(`spend-log.json`), and readings of the ledger's recent lines read on from
them. Where nothing usable is kept, such as after an upgrade that changes how
it is kept, every log is read once, eight at a time. `yoyo start` does that as
the new build starts, before it starts the dashboard, Slack or the scheduler,
so the first readings after an upgrade read on from what it kept like any
other; on this repository's own factory that takes about five seconds, and the
supervisor's log says how long it took. A reading made while nothing is kept,
because the summaries were deleted or the product was not started through
`yoyo start`, reads the logs itself, one process at a time: the dashboard,
`yoyo status` and the scheduler reading at the same moment wait for the one
reading the logs, then read on from what it kept, rather than each reading
every log. None waits longer than 45 seconds; one that would builds what it
needs itself. The page asks for it once a minute rather than every ten
seconds. The kept spend can be deleted at any time: the next reading reads the
logs again and keeps it afresh.

The epic lines read every conversation's log for the documents and the
questions put to you, and what each log held of those is kept too, under
`kept-readings/conversations` in the product's state directory, so a reading
reads only what each log gained since; `yoyo start` makes these as well. The
shared reading of the tracker every status reading is handed,
`tracker-reading.json`, keeps each item's notes once and the ready items as
identifiers of the items in its listing of every item. Whoever writes it also
writes `tracker-reading.copy` beside it: a summary of the same reading that
leaves out no field, stamped with the file it was made from and kept only once
it has been read back and found to give exactly the same reading. It holds the
description, design, acceptance criteria and notes of every closed item as one
block that is not decoded until a part of the status asks for one item's text,
such as a bug filed within two days of a merge, or a piece of a named epic; an
open item's text, a tenth of the whole, is read every time. A reader takes the
summary where its stamp is the reading's. Otherwise it reads the reading
itself and writes the summary again, and so does `yoyo start` as a new build
starts, so the first status after an upgrade does not read the whole reading.
Within one process a reading that has not changed is read only once. What Git
said about the code each document covers is kept the same way, in
`kept-readings/document-git-answers.json`
([keeping documents true](documents/keeping-documents-true.md)). Each
`yoyo status` also
takes every run that has ended from one saved copy beside the run index,
`runs/.ended-run-records.json`, holding each ended run's record without its
long text, its price where a named epic's cost read it, and a stamp of each
file it was read from; only a run still going, or one whose file changed since,
is read from its own record, and the copy is written again when that happens.
A copy written by another build is not used, and `yoyo start` writes a fresh
one as the new build starts. On this repository's own factory, with about five
thousand runs, the two together take the processor time of one status from
about 30 seconds to about 21, and the time it takes from about 10 seconds to
about 8, with the machine as busy as it usually is. All of these files can be
deleted at any time, at the cost of one longer reading.

At `/api/accomplishment` it serves what the spend of the current week and the
three before it accomplished — each role's passes by what they led to, each
review by whether it prevented a defect, and each completed item's full cost —
read exactly as `yoyo status --spend --from` reads it for any days
([what the spend accomplished](reporting/what-the-work-cost.md#what-the-spend-accomplished)). It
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
reading no build has ever produced is refused, with the failure. Every build
has a deadline: two minutes for the standing, five for a reading taken every
minute, and ten for what the spend accomplished. A build still running at its
deadline is recorded as failed then, its failure naming the step it was on —
`it had not finished after 2 minutes, the longest one reading is given, and it
was reading the named epics` — and the next build still waits for it to end,
so two builds of one reading never run side by side; what it returns once
stopped is only part of a reading, so it is set aside, and the failure stays
beside the last whole reading until the next build on schedule takes one. A
build counts toward `stale` only up to its deadline. The standing's
first build starts when the dashboard does. A request that arrives before any
build has finished waits four seconds at most, and is then refused saying how
long the first build has been under way, and the page asks again. A reading
nobody has asked for in five minutes stops being built until somebody asks
again, when it is served with its age while the next one is taken. Every poll of every tab once rebuilt the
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
  [`yoyo intervention`](steps-only-you-can-take.md#counting-your-hand-steps) counts them, and labelled a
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
`yoyo status <item>` lists it, with that run's `routing` (its pinned endpoints,
each attempt's endpoint asked for and served, every switch and wait, and what
each attempt cost, as
[seeing which endpoint served a run](configuration/run-models.md#seeing-which-endpoint-served-a-run)
describes) — which is what the page's
[card on an item](reading-the-dashboard-page.md#opening-a-work-item) reads. It costs a tracker command, so
the page asks for it when a card is opened and not before, and never reads the
tracker itself. An id the tracker holds nothing under is refused as not found,
in fixed words that do not name the id back; an id that is not the tracker's
shape is refused before anything is asked. A fifth is served the same way, one
[program manager](../designs/program-manager.md) instance at a time, at
`/api/program-managers/<agent>`: the instance exactly as the standing carries it
under `standing.program_managers`, and its current lane report whole beside it,
which is what the page's [card on a report](reading-the-dashboard-page.md#opening-a-program-managers-report)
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
is a [pinned outside file](configuration/conversations-and-reach.md#pinned-outside-files), declared by the record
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
not ([how long the heavy checks took](configuration/where-checks-run.md#how-long-the-heavy-checks-took-week-by-week)).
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
which draws `/api/documents`: every document in the document tree, and where
each design, specification, decision, and scoped invariant whose header names
the code it covers stands against it, with every design the review of every
design against the code or a check put on the list. It uses
the main page's token, reads the documents once a minute, and changes nothing.
It reads only the documents' headers, their text as the target branch holds
it, the record of document checks, the target branch's history, and, while epic
mode is on, the open epics as `yoyo document due` reads them, so it makes no
provider call and spends nothing.

The page draws the document tree: the overview at the top, each document under
the parent its header names, and a last branch, "Not placed in the document
tree yet", for every document that names no parent. Each branch opens and
closes with a caret; at first the overview and the documents directly under it
are shown and everything deeper is closed, and a branch you open or close stays
so as the page reads again. A branch says how many documents sit directly under
it, how many there and below need work, and, while epic mode is on, how many of
those are held until epic mode ends.

Each line shows the document's built value first, in square brackets, then its
state written as words beside its colour: **needs update**, where the last
check found the document untrue; **needs review**, where the last check could
not tell, code it covers has changed since it was last checked, or it was never
checked; **current**; or **covers no code** for a document with no code to be
checked against. While epic mode is on, a document due that no open epic
covers, by the same test the scheduled document pass applies, also says **held
until epic mode ends**, and a line under it says how it is released: you run
`yoyo document update <name>`, or an epic covering its code is named or
extended; for a document that covers no code it says instead that its owner
releases it by writing it from their own conversation with an open epic, or a
work item in one, among what it answers. Then come the document's name, its
kind and level, its path, and its size: the bytes of text below its header
against the limit its level allows, saying so where it is over. Under those, a
document that covers code shows how many days it has been behind the code, what
the last check found, how many commits to its code landed since, a link to the
forge's comparison of those commits where the remote is on GitHub, and an Open
link. The Open link opens the document in the editor
`services.dashboard.editor` names, VS Code by default, in the harness's own
copy of the documents as the target branch holds them, kept under the state
root and replaced when the branch moves, never your checkout.

A document's name opens the dashboard's own page for that one document, at
`/documents/<id>`, in a tab of its own; a click with Cmd, Ctrl or the middle
button does the same, as your browser handles it. That page shows the document
as the target branch holds it at the commit the Design Documents page was read
at: its stage, where it stands against the code, what is unsettled in it, each
problem with its place in the tree as the tree check finds it and who fixes it,
then its text. The stage is draft, waiting for approval, approved and not
landed, in the merge queue, or merged, read from the revisions the roles'
conversations keep waiting, and any but merged says the revision is not what
the main branch says. The commit
and the header are under *Technical details*. It reads the file from Git, never
from your checkout, through `/api/documents/<id>`, and the tree from
`/api/documents`, each needing the token; a new tab already has it. An id that
names no document in the tree is answered as any path the dashboard does not
serve.

Under the document's heading, above the text in either view, a line names the
document's parent: "Part of:" and the parent's title, linked to the parent's
own page here, in the same tab, so you can climb the tree one document at a
time to the overview. The overview says instead that it is the top of the
document tree and has no parent. A document that records no parent says it is
not placed in the tree yet, and one whose recorded parent is no document in the
tree at that commit names the id it records and says there is no page to link
to, rather than showing a link that leads nowhere.

The text has two views, and a switch above it, **Formatted** and **Raw**,
changes between them. Formatted, which the page opens on, shows the Markdown
as headings, lists, tables, code and links; Raw shows the text exactly as
written. The view you choose is kept in the page's address as `?view=raw`, so
a reload or a copied link opens the same view, and an address with no view
opens Formatted. In the formatted view, HTML written in a document, a script
included, is shown as text and never run. A relative link to another document
in the tree leads to that document's page here, keeping any `#heading` it
names, and is an ordinary link, so a click with Cmd or Ctrl held, or a middle
click, opens it in a tab of its own. A link to an `http` or `https` address
opens in a new tab. A link to any other file in the repository, a link to a
Markdown file that is not a document in the tree, and a `javascript:` link are
shown as their words with no link, because the dashboard serves nothing else.
Which paths are documents in the tree comes from `/api/documents/<id>`, whose
answer lists every one by its path beside the text.

Beside the text, or folded above it on a narrow window, is the tree, each
branch saying how much is unsettled under it, with a search over the title and
text of every document in the tree, made by the dashboard at
`/api/document-search` and quoting what it found. In the formatted view each paragraph and list entry is a
passage: Tab reaches each, and a click or Enter selects one and shows its
actions, Ask about this, Suggest an edit, What it connects to, and Copy link. A
passage under a goals document's Goals, a part's Rules that must hold or a
design's Decision, among others, is marked Agreed. Coming back returns you to
the passage last read. Two buttons above the text open Changes, what changed
since you last looked, and Conflicts, with passages not checked apart; each
entry opens its passage in place. These, the thread, the editor and the graph
are drawn from invented examples headed *Example, not from your records*, and
what you do in them stays in this browser ([the
design](../designs/document-tree-as-the-specification.md#7-the-document-page)).

The formatting is done in your browser by the Markdown library
`markdown-it`, version 14.1.0, which the dashboard serves itself, with HTML
turned off, so the page's security policy
is the one every page has and nothing is loaded from anywhere else. Like the
chart library below, it is a [pinned outside
file](configuration/conversations-and-reach.md#pinned-outside-files),
declared by the record
`internal/dashboard/assets/markdown-it.min.js.yoyodyne-source.yaml`, with its
license pinned beside it by
`internal/dashboard/assets/markdown-it-LICENSE.yoyodyne-source.yaml`; the
harness fetches both once those records are on the target branch. The page
loads the library only where it matches its record. A build without it, or
with one that does not match, shows Raw, with the Formatted button turned off,
and says the formatted view is not available.

The summary at the top says how many documents need work, how many of those
need an update and how many a review, and, while epic mode is on, how many of
them can be worked now and how many are held until epic mode ends, each with the
bytes of text the documents in it hold, and how a held one is released. It also says how
many code files no part description covers, which are due a part description
and which `yoyo document uncovered` lists. A document found to contradict
another document in the document tree is at needs update, with each
contradiction quoted under it, both passages and the commit they were read at,
and the summary counts how many there are; the number beside the main page's
link says how many of those due contradict another document
([keeping documents true of the code](documents/keeping-documents-true.md#contradictions-between-a-document-and-the-documents-above-and-below-it)).
Above the tree, a choice shows every
document, only those needing review, only those needing an update, or those
needing either, and a switch beside it shows only what can be worked now; while
either is set, every branch holding a match is drawn open, and a branch with no
match is not drawn.

While epic mode is on, a group above the tree lists the documents kept
waiting for the epics, each with **kept waiting** written beside it, or **kept
by your answer** once you have answered to keep it, and who has to act next, as
`yoyo status` lists them (see
[which epics the factory works on](epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on)). It is read from the harness's own
record of what epic mode did not start, beside the headers and history, and
still changes nothing.

`yoyo document behind` and `yoyo document due` list the same states in a
terminal, `due` with what each last check found and the week's budget,
`yoyo document check <id>` checks one document by hand, `yoyo status`
counts them, those held until epic mode ends with where each is named, and
the code with no part description in one line, and
[keeping documents true of the code](documents/keeping-documents-true.md#what-a-document-covers) says how a
document records the code it covers and how the quick check after each landing
decides its state.

### The pages under another address

Every page names its stylesheet, its scripts, its links to the other pages and
the readings it asks for relative to the address it was served from, never
from the top of the address. At the dashboard's own address that changes
nothing: the main page at `/` asks for `/api/standing`, and the page for one
document at `/documents/<id>` asks for `/api/documents/<id>`. Served under
`/factories/<name>/`, where
[the one dashboard](../designs/one-dashboard.md#2-reaching-a-factorys-own-dashboard)
shows a factory's pages and passes the rest of each address on to that
factory's dashboard, the same pages ask for `/factories/<name>/api/standing`
and `/factories/<name>/api/documents/<id>`, so each works there unchanged. The
main page has to be opened at an address ending in `/`, such as
`/factories/<name>/`: without the last `/`, what it names is looked for one
folder too high, so the one dashboard sends a request for `/factories/<name>`
on to `/factories/<name>/`. Each page works out the address it sits under in
`internal/dashboard/assets/page-address.js`.

The one dashboard judges each address under `/factories/<name>/` as the
factory will read it, decoded, and sends on that decoded address written again
in the standard way, so `/factories/<name>/%61pi/standing` is the reading
`/api/standing` and needs the token like any reading. Without the token it
sends on only a page or a file under `assets/`. An address that could name
another page once decoded or cleaned is refused as a bad request and nothing is
sent on: one carrying an encoded slash or backslash (`%2F`, `%5C`), a `.` or
`..` part, or two slashes together.

Shown under `/factories/<name>/`, every page also draws a bar at its top
(`internal/dashboard/assets/machine-bar.js`): the one dashboard's menu of
factories, each with its state, with this page marked in words, and the build
this factory's dashboard runs. It reads the menu from the one dashboard's own
`/api/view`, with the token the page already holds, which is the one
dashboard's token because the page is on the one dashboard's address. Where
that reading fails, the bar says so with the error and the page still works.
At the dashboard's own address it draws no bar.

### Serving the one dashboard

`services.dashboard.serve` says whom the product's dashboard serves: `own` is
its own page on `services.dashboard.port` and nothing more; `machine` is only
the one dashboard, with no page of its own; `both` is the two at once, for the
change from one to the other. Left out, it is `machine` while
`yoyo director start` has the one dashboard running for this machine home, and
`own` otherwise; `yoyo doctor` says which the factory uses, under
`service:dashboard:serve`, and the supervisor replaces the dashboard when the
answer changes, as it does for a changed setting. Only the dashboard the
supervisor starts serves the one dashboard. One started by hand serves its own
page whatever the setting says, and says so as it starts.

Under `machine` the dashboard the supervisor starts neither reads nor needs
the token `services.dashboard.token` names: it has no page of its own and
publishes no shared token, so a token file that is empty or
missing does not stop it starting, and `yoyo doctor` does not ask for one.
Under `own` and `both` the stored token is read and required as always.

Serving it, the dashboard listens on a second port on `127.0.0.1` that the
operating system chooses and no browser is told. That port answers only a
request carrying, as `Authorization: Bearer <secret>`, the secret the dashboard
made as it started, and only with the Host `127.0.0.1:<port>` or
`localhost:<port>` and no Origin header; anything else is refused before
anything is read. No page is ever served from that port's own address, so an
Origin there could only be a page elsewhere scripting at it: the one dashboard
checks the browser's Origin against its own address and leaves it off what it
forwards. Behind
the secret it serves the same pages and readings at the same paths as the
dashboard's own port, since the one dashboard takes `/factories/<name>` off the
front of an address before passing it on. The secret is published in the
dashboard's folder in the services folder, as `machine-secret` beside its
`token`, under the same file rules, so no session the harness starts can read
it. Every start makes a new one and publishes it over the last, so a secret
read before a restart opens nothing on the dashboard that replaced it, and a
dashboard that stops cleanly removes the file it wrote.

The secret is the one dashboard's and resolves to nobody. Who acts is the
person named in the `X-Yoyodyne-Person` header, which only the one dashboard's
forwarding sets and which is believed only on a request carrying the secret; on
the dashboard's own port it is ignored. That name is checked against this
project's `operators` settings: a person not named there acts on nothing, and
one named there acts only where they hold the grant the decision needs, as a
person's own token is held on the dashboard's own port. A request with no name,
which is what the one dashboard sends for its shared token, reads and acts on
nothing beyond reading. An act taken this way is carried out by the same code
and recorded the same way as from the dashboard's own page, and also recorded
on the product's record of your hand steps (`yoyo intervention list`) as that
person's, known by the `dashboard_token` namespace, through the one dashboard.
A question asked this way reaches the role naming the person who asked and that
it came through the one dashboard.

`yoyo dashboard address --json` is how the one dashboard finds the port, and
it is refused from a process the harness started for a role, as
`yoyo dashboard token` is:

```text
{
  "product": "yoyodyne",
  "serving": true,
  "port": 50112,
  "secret": "…",
  "build": "3d3d367a1b2c",
  "started_at": "2026-12-22T22:40:00Z",
  "ready": true
}
```

`ready` is false until the supervisor has confirmed the dashboard, before which
it answers nothing but its health. Where the dashboard is not serving the one
dashboard, `serving` is false and `why` says why: `services.dashboard.serve` is
stated as `own`, or is not stated while the director does not run the one
dashboard here; no dashboard the supervisor started is running; or the running
one was started before the setting or by a build without it. Where the setting
is not stated and the director runs the one dashboard, it says `machine` is the
default here, so a dashboard the supervisor has not yet replaced is not mistaken
for a choice to edit. Without `--json` the
command says the same in a sentence and names the secret's file rather than
printing the secret.

Under `machine` the dashboard opens no port a browser is pointed at, and its
line under **Services** names no address and no token file. It publishes no
shared token, since nothing would read one, and opens no readiness port of its
own. The supervisor confirms it instead by asking `/api/ready` on the port it
serves the one dashboard on, carrying the secret from `machine-secret`; that
port reaches only the dashboard just started, as the readiness port does. The
secret with no person's name reads and acts on nothing the shared token could
not, so the check gains nothing by it. A secret file that cannot be written
safely is treated as an unsafe token file is: the dashboard serves nothing, and
the supervisor leaves it down with the path and the reason rather than trying
again. Under `own` and `both` the supervisor confirms the dashboard with its
shared token on the readiness port, as below, and the secret does not make it
ready.

### The dashboard under the product

With `services.dashboard.enabled` set, the dashboard is one of the parts the
[supervisor](starting-and-stopping.md) starts, keeps running,
moves onto each new build, and stops with the product. Nobody starts or
restarts it by hand. This follows the design's rules for the dashboard under
the supervisor and for the generated token
([the dashboard design](../designs/dashboard-design.md#how-it-runs)).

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
dashboard just started and no other. Under `services.dashboard.serve: machine`
it publishes no token and opens no such port: the supervisor makes that request
on the port the dashboard serves the one dashboard on, which is its alone too,
carrying the one dashboard's secret instead ([serving the one
dashboard](#serving-the-one-dashboard)). A dashboard that does not become ready
within a minute is stopped and the start counted as failed, against the same
backoff and bound as a death. A dashboard is taken up as the product's only
where its record carries the start identity the supervisor wrote down and its
process is the one that start launched.

**Where the tokens are.** Every token the dashboard checks is kept in its own
folder in the harness's services folder, `services/dashboard-<product>/` under
the state root, which every session the harness starts — a developer run, a
reviewer, or a management role — is refused, so none of them can read a token
and take your decisions with it. The dashboard listens only on this machine's
own address, and every request for the read model and every act needs one of
those tokens, so a session can reach its port and still do nothing there. An
earlier build kept the file-stored tokens, `dashboard.token` and
`dashboard.<name>.token`, in the product's state directory, which every session
can read; the dashboard moves each into the services folder as it next reads
it, so the token your browser holds goes on working and you do nothing, and
`yoyo doctor` names one still in the old place.

A generated token is written to `services/dashboard-<product>/token`, in
folders of mode 0700 and a file of mode 0600 owned by you, by writing a new file and renaming it over the
old one, so a reader sees one whole token. A link, another owner, or wider
permissions at either path is refused and left as it is: the dashboard then
never becomes ready, serves nothing, and the supervisor leaves it down as
degraded with the path and the reason on the "Needs a human" line. It never
falls back to writing the token anywhere else. `yoyo dashboard token` prints
it, for you; it is refused from a process the harness started for a role.
`yoyo status` names the file and that command and never the value, and so do
the dashboard's log, its records, and the supervisor's. A token from the
`keychain` or `file` source that `services.dashboard.token` names is never
written there; the supervisor reads it from its store to make the readiness
request, and the dashboard serves under it as before.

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
- **each one's own token** — the file `dashboard.<name>.token` in the
  dashboard's folder in the services folder, or the file
  `services/secrets/yoyo-dashboard.<product id>.<name>`, appearing, changing, or removed;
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
whose `keychain` token file is missing is left unbound, and a shared token taken out of its
store is refused until it is stored again, with a person's own token still
reading and acting. None of this restarts the dashboard, so a generated shared
token a tab holds goes on working throughout. A configuration that does not
load leaves who it accepts as it was. Each change is said in the dashboard's
log, and what it could not apply — the person, and why, with the command that
stores a missing token — is recorded on its own record (`access_problems`),
said on its line under **Services** on `yoyo status` beside its health, and
given by `yoyo doctor` as a `dashboard-access` warning, until a later re-read
applies it. All of this used to be read a single time, as the
dashboard started, and an operator bound after that was refused until somebody
restarted it by hand.

**A changed port, address, token source, summary setting, or choice of whom
it serves is applied by the supervisor, with no new build.** These are what a
dashboard holds from its start, because a new one is a new listener, a new
shared token, or a new page. The dashboard reads `services.dashboard.port`,
`services.dashboard.bind`, `services.dashboard.token`,
`services.dashboard.hide_summary`, and `services.dashboard.serve` once, as it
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
it puts down every run it hosts until it is started again (each is kept and
continued then, but nothing moves meanwhile). A replacement that cannot be made ready on the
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
its token source is compared. The Slack service and the scheduler
record no such settings yet, so a change to a setting either of them holds
from its start is not compared with anything.

**What `yoyo status` says.** The dashboard's line under **Services** says the
process, the address it serves at, whether it is ready and since when, where
its token is, its log, and its build:

```text
  dashboard: running as pid 48216, serving at http://127.0.0.1:8765/ (ready since 2026-10-14 09:40 PDT), its token in …/services/dashboard-yoyodyne/token, which `yoyo dashboard token` prints, logging to …/projects/yoyodyne/state/dashboard.log, on build 3d3d367a1b2c since 2026-10-14 09:40 PDT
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
