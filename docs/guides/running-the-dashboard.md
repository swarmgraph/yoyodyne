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
checked_at: d561c21933173489bd011c37270fc1a16a802eaf
built: built
parent: dashboard
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-14T01:00:00Z
    reason: "moved out of docs/operations.md into the guides folder, a piece of splitting the operations guide by reader; the opening of the section 'Watching from a browser: the dashboard', through the paragraph on the /api/backlog answer, is moved as it was, with only its relative links fixed for the new folder, and this opening paragraph added."
---
# Running the dashboard: starting it, its token, and what it serves

Part of: dashboard

This guide is for an operator who wants to watch the harness from a browser on this machine, or read its answers from a script. It answers how to start `yoyo dashboard` by hand or let the product start it, where its token comes from and whether it outlives a restart, what each JSON answer at `/api/standing`, `/api/summary`, `/api/throughput`, `/api/spend`, `/api/accomplishment`, `/api/delivery`, `/api/items/<work-item-id>`, `/api/program-managers/<agent>`, and `/api/backlog` carries, and how old a served reading may be and why, and then what [the backlog page](#the-backlog-page), [the delivery page](#the-delivery-page), and [the Design Documents page](#the-design-documents-page) draw from them. How the dashboard runs under the product, and the main page it draws, are described in [the operations guide](../operations.md#the-dashboard-under-the-product).

## Watching from a browser: the dashboard

`yoyo dashboard` serves what `yoyo status` reads — [the
summary](reading-where-things-stand.md#where-things-stand-in-five-answers-the-summary), the four lines, the
capacity state carried under them, what the harness is spending, and what
landed — to a browser on this machine, as one page of nine sections opening
with what waits on you and then the summary, with the reports not yet handled,
the merge queues, your interventions, and the MCP calls shown in their places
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
product](../operations.md#the-dashboard-under-the-product) is how. Started by hand, as below, it
still binds 127.0.0.1 and serves on `--port`, and answers to that address and
`localhost` alone; the one thing it reads from the entry is `token`, and it
reads that whether or not the entry is enabled. Whichever way it was started,
who it accepts — each person's own token, and a stored shared token — is read
again every ten seconds while it runs ([who the dashboard accepts is applied
while it runs](../operations.md#the-dashboard-under-the-product)).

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
own](../operations.md#deciding-from-the-page); with nobody bound it says the page reads only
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
[`yoyo doctor`](setting-up.md#checking-the-installation) prints under `service:dashboard`:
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
`yoyo status <item>` lists it — which is what the page's
[card on an item](../operations.md#opening-a-work-item) reads. It costs a tracker command, so
the page asks for it when a card is opened and not before, and never reads the
tracker itself. An id the tracker holds nothing under is refused as not found,
in fixed words that do not name the id back; an id that is not the tracker's
shape is refused before anything is asked. A fifth is served the same way, one
[program manager](../designs/program-manager.md) instance at a time, at
`/api/program-managers/<agent>`: the instance exactly as the standing carries it
under `standing.program_managers`, and its current lane report whole beside it,
which is what the page's [card on a report](../operations.md#opening-a-program-managers-report)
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
extended. Then come the document's name, its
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
at, and names that commit: its header and its whole text exactly as written,
not formatted. It reads the file from Git, never from your checkout, through
`/api/documents/<id>`, which needs the token like every other reading; a new
tab already has the token from the browser's storage. An id that names no
document in the tree is answered as any path the dashboard does not serve.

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
counts them, those held until epic mode ends, and the code with no part
description in one line, and
[keeping documents true of the code](documents/keeping-documents-true.md#what-a-document-covers) says how a
document records the code it covers and how the quick check after each landing
decides its state.
