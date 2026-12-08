# yoyodyne-ifd.428.126.4.24: why listings of open and ready work still ran past 10 seconds

All times are Pacific (PST). Measured on the live factory on November 19, 2026
from the tracker's own call records (`tracker-calls` and `tracker-slow-calls`
in the product's state), 00:00 to 10:08, with the store at about 40 MB.

## What the records show

bd lets one command into its store at a time, reads included, so a listing is
slow when many other commands are made around it. Between 00:00 and 10:08,
`yoyo work --watch` (one process) made 39,502 single-item `bd show` calls, about
2,000 an hour and about seven times as many as reconcile and the dashboard
together (reconcile 4,224; the dashboard 1,469 listings and ready reads). The 10-hour
sum of the time those calls took was 134,551 seconds, so on average several
were always waiting for the store at once, and 2,144 of them ran past 10
seconds, as did 190 of the watch's listings, 139 of the dashboard's ready reads
and 28 of `yoyo status`'s listings.

Of the watch's reads from 10:00, 9,694 were made by no recurring pass and the
rest by the recurring passes: the Lead Product Manager's sweep (4,093), the
program manager's (1,667), the architect's (1,008) and the development
manager's (700). One sweep made 763 reads in 43 minutes of 71 different items,
about ten reads of each. The items read most were parents (the same few,
read 400 to 570 times in the day).

## What waits on what

When a role reads an item, the harness adds an "inherited block" line
(`renderInheritedBlocks`, `internal/chat/inherited.go`): it reads each parent
of the item up to the top, then reads the whole chain again to judge whether the
parent is waiting on the item itself, and reads the work each parent waits on.
Each read of a child under a deep parent therefore made several `bd show` calls
for the parents alone, and a pass reading dozens of siblings read the same few
parents hundreds of times. Each call costs the store about 0.6 seconds held
exclusively, so the passes kept the store busy for a large part of every hour
and every listing queued behind them. Neither the store's size nor separate
processes was the cause.

## The fix

A session now keeps the parents it read for the inherited-block line for one
minute (`internal/chat/ancestorreads.go`), and forgets them when it carries out
any tracker action other than a read. Two sibling reads read their shared
parent and its blockers once.

## After that fix: the reads made by no pass

That fix landed at 15:40 (pull request #2224) and did not end the slow
listings: maintenance's reading at 16:54, from a build carrying it, found 30 of
112 listings over 10 seconds. The records from 17:00 to 19:00, with the store
at about 78 MB, show why. In the hour from 17:00, `yoyo work --watch` made 926
single-item reads that no pass asked for, which took 5,099 seconds between
them, more than any other caller (the four recurring passes together made
1,176, and reconcile 199); 39 of 179 listings ran past 10 seconds. In the hour
from 18:00 it made 675 such reads taking 3,073 seconds, and 53 of 163 listings
ran past 10 seconds.

Read in order, those reads come from two places in every pull and every merge
queue pass, each reading one item per `bd show`:

- **The merge queue's choice of its next entry** (`queueOrder.pick`,
  `internal/orchestrator/mergequeueorder.go`) read every waiting entry's item,
  one after another. The worker and the promoter each choose in every pass, and
  a waiting queue goes round once a minute, so the ten entries waiting that
  evening were read twice a pass, about 20 reads a minute while passes ran. The
  same ten items, the queue's entries, were each read 22 to 26 times in the hour
  from 18:00; the items read 14 times or more made 448 of the 926 reads in the
  hour from 17:00.
- **The pull's reading of the development manager's decisions to wait**
  (`endWaits`, `internal/readmodel/holds.go`, run by every pull through
  `HeldForAPerson`) read the work each standing wait named and then each held
  item's parents to the top, to tell a wait that can never end. With dozens of
  standing waits, every pull made about sixty reads, one after another, of the
  same items (the waited items and parents such as yoyodyne-ifd.428 and
  yoyodyne-ifd), every few minutes.

## The second fix

Both now read what they need together, in one batched read naming every item
(`beads.Client.ShowMany`, then a `bd show` of all of them; see the third fix
for why it no longer is): the queue reads all its entries' items in one call
per choice, and the pull reads the standing waits and held items in one call
and their parents in one call for each level above them. A batch the tracker
does not answer is not followed by a read of each item alone, which would wait
on the same store again: the queue then chooses in admission order and says the
tracker could not be read, and each wait says it could not be read, as either
did when every single read failed.

## After the second fix: a batched read held the store for every item it named

The second fix landed at 22:59 on November 19 (pull request #2248) and cut the
number of calls by about three quarters, but not the timeouts: maintenance's
reconcile step timed out twelve times overnight, and its limits step still
found a fifth to a third of listings over 10 seconds. The records from 00:00 to
05:00 on November 20, with the store at about 100 MB, show why.

Batched reads were the slow calls. In the hour from 04:00 there were 784
tracker calls taking 11,643 seconds between them; the 29 batched reads of 10 to
19 items took a median of 47 seconds each, and none ran without another call
waiting beside it. Timed one at a time on a copy of the store taken at about 05:15
(copied while the live store was written, and it opened and answered normally),
with nothing else running, `bd show` costs about half a second for each item it
names, all of it with the store held:

| Read on an idle copy | Took |
| --- | --- |
| `bd show` of 1 item | 0.6s |
| `bd show` of 5 items | 2.8s |
| `bd show` of 10 items | 5.7s |
| `bd show` of 20 items | 11.3s |
| `bd show` of 50 items | 30.6s |
| `bd list --id=…` of the same 23 items as a 9.0s `bd show` | 0.4s |
| `bd list --status=open` | 0.6s |
| `bd ready` | 0.4s |

Three listings started half a second into a 20-item `bd show` on the copy all
finished only after it did. So a batch saves the waits to get in, as the second
fix meant, but not the time inside: a read of 20 items held the store for 11
seconds at a stretch, every listing behind it waited the whole time, and on
the live store, with other calls already waiting, that became the 2-minute
timeouts. Counting each call at what it costs alone (half a second for each
item a `bd show` names, about half a second for anything else), batched reads
held the store for 1,037 of 1,586 seconds in the hour from 00:00, 991 of 1,395
in the hour from 02:00, and 686 of 1,142 in the hour from 04:00: two thirds of
the time the store was held, from about one call in ten.

The read of `yoyodyne-ifd` that reconcile was seen waiting on is the top of
the work tree, an item the tracker holds, read while climbing to a held item's
top parent; it is not a read of a wrong identifier. Reading a run identifier
as a work item is yoyodyne-ifd.428.174's to fix.

## The third fix

`beads.Client.ShowMany` now reads the items named with one `bd list --id=…`
for each fifty, which holds the store about as long as a read of one item,
whatever the number. A listing names each linked item but not its status or
title, which `bd show` gives and the callers judge waits by, so the linked
items not already read are read the same way in one more call, and each link
is given exactly what `bd show` gives it. Every caller of a batched read (the
merge queue's choice, the pull's reading of standing waits, reconcile's and
the passes' reads ahead) is unchanged and gets the same answer:
`TestShowManyConformance` reads items with a parent, a blocker read beside
them and a closed blocker against bd itself, and requires each to be what a
read of it alone gives. A batch of 20 items now holds the store for under a
second where it held it for 11. A listing narrowed to named items is logged
as a read of them, so the limits step does not count it as a listing of open
work.

## Left for after the change runs live

Whether every listing of open or ready work then stays within 10 seconds for a
full hour, and whether `yoyo status`'s listing of the items not closed does,
needs the new build running, and is recorded after that. If listings still run
over, the next largest holders of the store are single-item reads (450 to
520 an hour, about 270 to 310 seconds held, the recurring passes' and reconcile's among
them) and the scheduler's writes of why it passed an item over (50 to 200
updates an hour, up to about 140 seconds held).

## After the third fix: the store was idle most of the time, and calls still waited

The third fix landed at 07:05 on November 20 (pull request #2308), and the
scheduler ran it from 09:35. Batched reads fell from a median of 24 to 28
seconds to 1.9 seconds, but in the hour to 09:28 maintenance still found 28 of
82 listings over 10 seconds, and 27 of 135 in the hour to 10:48.

The records from 10:00 to 12:00, with the store at about 130 MB, show that the
store was not busy enough to explain the waits. The harness made 1,678 calls
and its callers waited 16,682 seconds for them between them: two to three
calls waiting at any moment. Timed alone on a copy of the store taken at about
11:57 (126 MB), every kind of call those were costs under two seconds: a
single-item `bd show` 0.5 to 0.75 seconds, `bd ready` 0.5, a listing of every
status 1.5, `bd export` 1 to 4, and an update 0.55. At those costs the
harness's 1,678 calls held the store for about 1,000 to 1,250 of the 7,200
seconds, under a fifth of the time. Yet 295 of them took more than 10 seconds,
and 32 ran to the two-minute limit.

The processes the slow-call records name beside each stopped call include
commands no part of the harness makes: `bd --sandbox show yoyodyne-ifd --json
--include-dependents`, `bd --sandbox list --json --tree=false --status …`,
`bd --sandbox blocked`, `bd --sandbox ready --limit 1000` and
`bd --sandbox epic status`. Of the 22 slow-call records from 10:00 to 12:00,
20 name one of these beside the stopped call, and 10 the read of the top item
with all its dependents. Nothing in
this repository runs bd with `--sandbox`, `--tree=false` or
`--include-dependents`; they come from a program outside the harness reading
the same store, such as a board that shows the tracker. Each costs 0.5 to 1.7
seconds alone on the copy, so they are a few more callers rather than long
holders.

What turns a store busy a fifth of the time into two-minute waits is how bd
waits for it. A bd that finds the store taken does not wait in line; it sleeps
and tries again, sleeping longer each time. On the copy, with nothing else
running:

| Test on the copy | Result |
| --- | --- |
| One caller making 8 single-item reads in a row | longest 1.6s |
| Three callers making 8 each at once | longest wait 21.3s |
| Six callers making 8 each at once | longest wait 48.2s |
| Three reads started 0.15 to 0.26s into a 0.65s listing | got in 0.5, 1.1 and 3.1s after it ended |

In a line served in order, the longest of those waits would have been about 2
and 4 seconds. Whichever bd happens to try next when the holder finishes gets
in, usually one that has just arrived, and the one that has waited longest is
the one sleeping longest, so it keeps losing. With two to four callers always
waiting on the live factory, some caller kept losing for the whole two minutes.
That is the cause the earlier fixes did not reach: they made fewer and cheaper
calls, but each call still entered bd's lock in no order, and the store's size
does not enter into it.

## The fourth fix

Every bd call the harness makes on the live store now waits for its turn
before starting bd, and the harness's calls are served in the order they asked
(`internal/beads/turns.go`). The line is a directory of tickets inside the
store's own directory, so every harness process reaching the store shares it:
a ticket is named for when it was taken, is held under an advisory lock while
its call waits and runs, and is removed when the call ends. A call starts bd
only when no earlier ticket is still held, so at most one of the harness's bd
processes is ever waiting on bd's own lock, and only against processes the
harness does not start. A ticket left by a process that died is one nobody
holds, and the next caller removes it. A call whose turn does not come within
its bound is not made and reads as unanswered, as a call bd's own bound
stopped does.

The time a call waits for its turn, and a listing's wait for the listing lock,
is now logged with the call (`waited` in the tracker call records), and the
limits step judges a listing by what its caller waited for the answer, both
waits and bd's own time together. A call that never got its turn is logged
too, as stopped at its limit. Without that, moving the wait out of bd into the
line would have made listings look quick to the limits step while their callers
waited as long as before.

The line was checked against bd itself, on a copy of the store taken at about
14:30 (154 MB): six processes, each making eight single-item reads through the
harness's client, against six shell loops making the same reads with bd
directly, run alternately twice while the machine was loaded by other work.
Loaded, one read alone took 0.6 to 2.5 seconds, so each run is judged by its
longest wait against the average time a read held the store:

| Six callers, eight reads each | Average read | Longest wait |
| --- | --- | --- |
| bd directly, first run | 2.8s | 88.1s |
| through the line, first run | 2.2s | 16.9s |
| bd directly, second run | 2.6s | 98.3s |
| through the line, second run | 0.9s | 7.3s |

Directly, the longest wait was 32 to 38 times an average read and came within
half a minute of the two-minute limit; through the line it was about eight
times, close to the six a line served in order allows, and the 48 reads took no
longer in all. The hour from 13:00 on November 20 showed the same cause on the
live factory: 942 calls whose times added to 11,697 seconds, 203 of them over 10
seconds and 23 at the limit, though at about 0.6 seconds each they needed the
store for under a sixth of the hour. The 43 slow-call records from 12:00 to
14:50 name `bd --sandbox` reads beside the stopped call 25 times, the read of
the top item with all its dependents 15 of them.

The programs outside the harness keep using bd's own lock. If the hour after
this fix still finds listings over their bound, the waits recorded with each
call say whether the time went in the line, which would mean the harness's own
calls are too many, or inside bd, which would mean those outside processes are
holding the store; the slow-call records name them.

## After the fourth fix: calls the harness repeated for nothing

The fourth fix landed at 23:18 on November 20 (pull request #2419) and the
scheduler ran it from 02:17 on November 21. It did what it was for: from 03:00
to 05:40 no two of the harness's bd calls ran at once, and a harness bd was
running about 60% of the time. Listings over 10 seconds fell to 6 of 220 in
the forty minutes from 02:20, but rose again to 45 of 149 in the forty minutes from
05:00, when developer runs and their checks were loading the machine and a
single read that costs 0.44 seconds on an idle machine took several seconds.
With every call in one line, whatever the harness asks the store for, it asks
in turn, so the number of calls it makes is what decides how long the line
behind a listing is.

Read by what they asked, the records from 03:00 to 05:40 show two callers
making a third of all the harness's calls without any effect:

| Hour from | All calls | Landing sweep writes | Red-target reads |
| --- | --- | --- | --- |
| 02:00 | 1,548 | 215 | 186 |
| 03:00 | 1,924 | 406 | 324 |
| 04:00 | 1,742 | 243 | 216 |

- **The landing sweep's writes** (`ConversationLander.Settle`,
  `internal/orchestrator/conversationlanding.go`). Three items the architect's
  conversation carries, yoyodyne-ifd.437.33, 437.42 and 437.82, had their
  revisions in the designs, so every pull wrote the revision onto each,
  asked bd to close it, was refused because each waits on an open item
  (yoyodyne-ifd.430.57 or 436.15), and wrote the record off again: nine
  writes a pull, each a commit to the store, for as long as the blockers
  stood.
- **The red-target reads** (`CarryOut.targetRedAnswered`,
  `Rearmer.targetRedAnswered`, `Reconciler.openRedTargetItems`). A merge
  withdrawn because its target's check was red waits on the items filed for
  that check, yoyodyne-ifd.436.4 and 141.5. Each pass of the carry-out, and
  each reconcile, read whether they were closed with one `bd show` per item:
  each of the two was read 307 times between 03:00 and 05:40.

Neither the store's own automatic backup nor bd's git hooks was the holder:
bd backs the store up every fifteen minutes from whichever command runs
next, and a backup was being written during only 11 of the 142 harness calls
since midnight whose bd ran past 30 seconds; the hooks open no store with
this configuration. The slow-call records still name `bd --sandbox` reads
from outside the harness beside most calls stopped at their limit, and the
harness made 103 reads of a run identifier (run-c722ce64…) as if it were a
work item, which is yoyodyne-ifd.428.174's to fix.

## The fifth fix

The landing sweep now leaves an item that waits on unfinished work open
without writing anything, using the same reading of its blockers the queue
and the claim make (`beads.WorkItem.WaitingOn`), and says so beside the pull;
the first pull after the blocker closes closes it.

The three red-target readers now read every item a merge waits on with one
listing (`beads.Client.Statuses`, a `bd list --id=…` that does not read the
items they link to), and read an item alone only where that listing does not
answer for it. Between them the two changes take out about a third of the
harness's tracker calls in the hours measured.

Whether every listing of open or ready work then stays within 10 seconds for
a full hour of ordinary work, with developer runs loading the machine, needs a
build carrying this running on the live factory, and is recorded after that.

## After the fifth fix: listings waited twice, and every call paid for the store's journal

The fifth fix landed at 07:55 on November 21 (pull request #2457). With
developer runs working again after 09:08, the limits step still found 32 of
180 listings over 10 seconds in the hour to 10:33, and 43 of 144 in the hour to
10:48. The call records from 09:00 to 13:30, with the store at 250 to 280 MB,
show where a listing's time went:

| Listing | Listings | Over 10s | Mean wait for its turn | Mean run | Over-bound: wait, run |
| --- | --- | --- | --- | --- | --- |
| items not closed | 320 | 96 | 9.2s | 3.3s | 27.0s, 7.4s |
| items ready to start | 202 | 71 | 11.9s | 3.6s | 29.8s, 7.8s |

Four fifths of an over-bound listing's time was spent waiting before bd
started. The harness's calls kept the line busy for 2,500 to 3,000 seconds of
every hour, three quarters of it or more, at 700 to 1,200 calls an hour.

Two things made that wait long.

**Listings waited twice.** A listing took a lock shared by every listing
(`listings.lock`, from before the line) and held it while it waited for its
turn in the line. A second listing could not join the line until the first had
waited and run, and then waited its own turn from the back. Listings waited
about three times as long as other calls: a mean of 8 to 9 seconds against 3
to 4, and a 90th percentile of 21 to 26 seconds against 5 to 8.

**Every call paid for the store's journal.** Dolt writes each change to a
journal file beside the store, and the cleanup (`bd gc`) folds it into the
store's tables. While a journal exists, every bd process, a read included,
rewrites the journal, its index and the store's manifest when it opens the
store, and the time goes waiting on the disk rather than computing: a read
used 0.12 seconds of processor time in 1.9 seconds. Timed on a copy of the live
store taken at 13:32 (266 MB, a 103 MB journal from nine hours of writes since
the 04:13 cleanup), on the machine while developer runs used it, each figure the
range over several runs taken in turn:

| The copy | One-item read | Listing not closed | Ready listing |
| --- | --- | --- | --- |
| as taken, 103 MB journal | 1.4 to 3.6s | 1.8 to 2.9s | 1.2 to 1.5s |
| cleaned up, then 60 writes (2.8 MB journal) | 0.8 to 3.1s | 0.8 to 2.3s | 0.9 to 1.4s |
| cleaned up, then one write | 0.6 to 1.2s | | |
| cleaned up, no journal | 0.12 to 0.29s | 0.20 to 0.33s | 0.19s |

So a store with any journal costs every call several times what one without
costs, and the harness writes to the store every few minutes, so it nearly
always has one. In the hours from 02:00 to 05:00, with no developers working,
the median call took 0.4 to 0.5 seconds; with developers loading the disk it
took 1 to 2 seconds, and the line filled.

The calls still run to the two-minute limit sometimes, and those stop the line
behind them: each of the 12 slow-call records from 09:00 to 13:30 names a
`bd --sandbox` process from outside the harness holding the store.

Separately, the landing sweep was still writing yoyodyne-ifd.437.82 three times
a pull. It waits on yoyodyne-ifd.436.15, which a run had claimed, and the pull
reads items with listings, which name a blocker without its status, while the
queue counts only admitted work as unfinished, so the fifth fix's check missed a
blocker already in progress.

## The sixth fix

A client whose calls wait in the line takes no listing lock
(`Client.runLocked`, `internal/beads/listingshare.go`): a listing joins the
line as soon as it is asked, in the order it asked, like every other call. The
line already lets one of the harness's bd processes into the store at a time.
A client whose calls do not wait in the line still takes the lock.

The landing sweep counts every item the pull read that is not closed, the
claimed ones included, as unfinished work when it reads what an item waits on
(`landingWaitsOn`, `internal/orchestrator/conversationlanding.go`).

The line was checked on two copies of the store taken at 13:32, each with its
103 MB journal: the client before the change on one and after it on the other,
run side by side for eight minutes so both saw the same load on the machine,
each with four processes reading one item every 12 seconds and three listing
every 30 seconds, about the live mix:

| Eight minutes | Listings over 10s | 90th percentile | Slowest |
| --- | --- | --- | --- |
| before, items not closed | 5 of 24 | 24.3s | 45.5s |
| after, items not closed | 5 of 24 | 20.4s | 33.2s |
| before, ready | 5 of 21 | 35.0s | 77.8s |
| after, ready | 5 of 24 | 21.6s | 35.5s |

The change shortens the longest waits but does not bring listings within 10
seconds while every call pays for the journal: the line stays nearly full. That
needs the store opened once rather than by every call, as bd's server mode does,
or a bd that does not rewrite the journal on every read. Moving the live store
to server mode is the open question in the design on keeping the store small
(docs/designs/tracker-store-size.md), and it needs a `dolt` binary this machine
does not have, so it was not measured here.

## Server mode measured on a copy: not adopted, because a developer run can reach the server

The design on keeping the store small adopts bd's server mode only if every
one of four conditions holds (docs/designs/tracker-store-size.md, "The
decision: server mode, on four conditions"), and build piece 7 checks the first
three on a copy (yoyodyne-ifd.428.126.4.28). It was measured on November 22,
2026, from 10:54 to 11:15, on two copies of the live store taken at 10:54
(364 MB, a 130 MB journal), with nothing on the live factory changed. The
machine's load average was 11 to 14 throughout, with developer runs working.

**Which dolt.** bd 1.1.2's documentation names no version of `dolt` for server
mode: it says to install it with `brew install dolt` or from dolt's latest
release, and bd's own embedded engine is a dolt build from June 5, 2026. The
`dolt` 2.7.6 the operator had installed on this machine at 19:00 on November 21
was used rather than a second install in a scratch folder. It opened the copy
and served it, and after it had served the copy, bd opened the same copy
directly and exported exactly what an untouched copy exports.

**How it was run.** One copy was served by `dolt sql-server` listening on
127.0.0.1 only, behind a password made for the measurement, and read by bd in
server mode. The other was opened directly, through the harness's own client,
so every call waited its turn in the harness's line as on the live factory.
Both ran side by side for eight minutes, each with four callers reading one
item every 12 seconds and three listing every 30 seconds, alternating the
listing of items not closed (`bd list --json --limit=0`) with the ready
listing (`bd ready --json --limit=0`). The reads through the server were bd
processes run directly, which is what the harness's client does for a server,
since a call to a server does not wait in the line.

| Eight minutes, side by side | Calls | Median | 90th percentile | Slowest | Over 10s |
| --- | --- | --- | --- | --- | --- |
| through the server, one-item read | 160 | 0.10s | 0.13s | 0.15s | 0 |
| through the server, items not closed | 24 | 0.17s | 0.19s | 0.25s | 0 |
| through the server, ready | 24 | 0.15s | 0.17s | 0.21s | 0 |
| opened directly, one-item read | 160 | 1.56s | 2.33s | 4.18s | 0 |
| opened directly, items not closed | 24 | 1.37s | 2.57s | 3.11s | 0 |
| opened directly, ready | 24 | 0.91s | 2.68s | 3.00s | 0 |

**Condition 1, fast enough: met.** No listing through the server took over 10
seconds (the slowest took 0.25 seconds) and the median one-item read took 0.10
seconds, against a bound of half a second. A read through the server costs
about a fifteenth of a direct one. Opened directly, nothing ran past 10
seconds either in these eight minutes, unlike the run behind the sixth fix,
because only these seven callers shared the copy's line, not the factory's
700 to 1,200 calls an hour.

**Condition 2, no developer run can reach the server: not met.** This
measurement was itself made from a developer run, in the confinement the
harness gives every developer run on Claude Code, and from there it connected
to the server's port on 127.0.0.1 and read and listed through it. The same run
also opened a connection to a port held by a program outside the run that had
nothing to do with the measurement, so the connection is not allowed only
because the run started the server itself. The connection is allowed by
design: the harness gives every Claude Code developer run
`sandbox.network.allowLocalBinding`, so that tests can start a server on
127.0.0.1 (`developerSettings`, `internal/backend/claudecode/backend.go`;
docs/guides/configuration/check-environment.md), and that grant also lets the run connect to any
port on the machine's own address. The password stopped every connection made
without it, as user `beads` and as `root`, but the design asks that the run's
confinement refuse the connection, and it does not. The run can also read
files under the harness's state directory, where the design would keep the
password. A Codex developer run's network is switched off, so this
concerns Claude Code runs only.

**Condition 3, bd's own setting: found.** bd reads which way to open the store
from `.beads/metadata.json`, which bd keeps out of Git in every clone, and from
`.beads/config.yaml`, which is committed, and environment variables override
both. In `metadata.json`, `"dolt_mode": "server"` turns server mode on and
`dolt_server_host`, `dolt_server_port` and `dolt_server_user` say where the
server is; bd warns that `dolt_server_port` there is deprecated but obeys it,
and without it bd uses the port in a `dolt-server.port` file it keeps in
`.beads`, or 3307. The password is read from `BEADS_DOLT_PASSWORD` or from a
credentials file (`BEADS_CREDENTIALS_FILE`, by default
`~/.config/beads/credentials`), one section per host and port. With only
those local settings and a credentials file, a bd given no environment of its
own read through the server. Without the password it was refused, and with no
server listening it failed at once ("Dolt server unreachable … connection
refused"); in neither case did it open the store's files directly. Not tried:
a bd left to start a server of its own (`BEADS_DOLT_AUTO_START` not set to
0), which would serve bd's default data directory, `.beads/dolt`, rather than
the store, unless `bd dolt set data-dir` points it there.

A bd opening the store directly while the server ran was not a second writer
on it: the server holds the store's lock file, and the direct bd waited for
374 seconds without opening anything, then opened the store and answered the
moment the server stopped. So a direct opening beside the server waits rather
than writing beside it, but it waits as long as the server runs, and whatever
is waiting gets in as soon as the server stops, before anything restarts it.

**The exports, taken each way: the same items with the same fields.** Of
2,202 items, none differed in any field. The only difference
was the order bd lists an item's dependencies in, which differed in 144 items;
sorted, the two exports are identical. The served copy, exported directly
after the server stopped, was byte for byte the export of the copy that was
never served. A move to server mode would therefore change the committed
export once, by reordering those dependency lists. The server also adds a
`stats` database inside the store's `.dolt` directory, which direct opening
ignored.

**Outcome: not adopted.** Condition 2 failed: a developer run under its
confinement is not refused when it connects to the server's port. Conditions
1 and 3 hold and the exports agree, so if the developer sandbox stops letting a
run connect to local ports it did not open, or the server is reached some way
the sandbox refuses, these figures still stand and only condition 2 needs
checking again. Until then the shared listing (build piece 10) is the route
that carries the limit, as the design says, and pieces 8 and 9 are not built.

## The server built, and left off (yoyodyne-ifd.428.126.4.30)

Read on November 25, 2026, with dolt 2.7.6 and bd 1.1.2 on a store made for it:

- **A socket file alone is not possible.** bd can connect through one
  (`BEADS_DOLT_SERVER_SOCKET`), and dolt can open one (`--socket`), but dolt
  opens its TCP port as well: asked for a socket on a port already taken, it
  refuses to start with "Port … already in use", and it refuses port 0 and an
  empty host. Only the password condition is left, so under the decision on
  developer runs and local services the server stays off until every role
  is refused the services folder on both Claude Code and Codex
  (yoyodyne-ifd.435.98 is the Codex half).
- **dolt writes a second secret beside the data it serves.** `.dolt/sql-server.info`
  in the served directory holds the password of a local superuser,
  `__dolt_local_user__`, which connected through the port with it. The server is
  therefore given a `.dolt` that is a link into the services folder.
- **metadata.json is committed here.** The account above says bd keeps it out of
  Git in every clone; in this repository, and by bd's own ignore file, it is
  tracked. The setting that is local is `.beads/.env`, which bd reads and its
  ignore file leaves out, and which an environment variable overrides.

## What was left: the run of checks on main

Read on November 28, 2026, at about 19:10 AKST, from the harness's own records
of every tracker call it made from 20:00 AKST on November 26 to 19:07 AKST on
November 28 (the records go back two days), with the store opened directly
(`"dolt_mode": "embedded"`, 659 MB on disk). Each record gives how long the
call waited for its turn in the harness's line of calls before bd started, and
how long bd then ran.

| Listing | Listings | Mean wait | Mean run | Over 10s | Over-bound: mean wait, mean run |
| --- | --- | --- | --- | --- | --- |
| items not closed | 5,571 | 0.3s | 0.61s | 27 | 12.8s, 5.3s |
| items ready to start | 2,223 | 0.3s | 0.48s | 10 | 17.0s, 3.2s |

So an ordinary listing now takes well under a second, and of the 37 that went
past 10 seconds, about seven tenths of the time was spent waiting for a turn
and three tenths running. Both kinds of time grow in the same place. 25 of the
37 came in the 49 minutes the supervisor's daily run of `make race` over the
whole module on main was running (16:06 to 16:31 AKST on November 27 and
16:06 to 16:30 AKST on November 28, internal/maincheck). In those minutes 25 of
57 listings went past the bound, against 12 of 7,735 at every other time:

| Every tracker call | Calls | Mean wait | 90th percentile wait | Mean run |
| --- | --- | --- | --- | --- |
| while the run on main ran | 548 | 7.7s | 22.8s | 4.19s |
| at every other time | 82,649 | 0.2s | 0.5s | 0.56s |

While it ran, every bd process took about seven times as long, so the line was
busy for 79% of the time and each call waited behind the ones before it. That
run uses every core and keeps the machine paging: the heavy check record shows
181 MB of memory free as it started and a load average of 119 to 133 as it
ended. Of the other 12 listings over the bound, none came while any heavy check
was recorded as running; they fell in spells of 10 to 20 minutes of slow
calls while developer runs worked, which this change does not touch.

**Measured on a copy.** The live store was copied at 19:08 AKST on
November 28 (659 MB) and read by bd directly, one call after another: the
listing of items not closed, the ready listing and one item, with two seconds
between rounds. Meanwhile the whole module's race tests were run in this run's
worktree for about three minutes at a time, compiled first so each run was
testing rather than compiling, with the live factory working beside it:

| While the race tests ran | Listing not closed: median, slowest | Ready listing: median, slowest | One item: median, slowest | Calls over 10s |
| --- | --- | --- | --- | --- |
| at the harness's own priority | 7.7s, 13.0s | 4.3s, 14.4s | 12.5s, 23.7s | 6 of 18 |
| `taskpolicy -c utility -d throttle` | 3.1s, 5.5s | 1.7s, 2.6s | 3.4s, 8.3s | 0 of 48 |
| `taskpolicy -c background -d throttle` | 1.3s, 2.0s | 0.7s, 1.1s | 1.1s, 1.9s | 0 of 90 |
| nothing extra running | 0.7s, 1.4s | 0.4s, 0.7s | 0.6s, 1.0s | 0 of 117 |

The machine paged in about 1.3 million pages (21 GB) in each three minutes of
race tests whichever way they ran, and 0.9 million in the three minutes with
nothing extra running, so the priority does not change how much memory is in
use; what it changes is who is served first.

## The seventh fix

A check run asked to yield starts at a lower priority than the harness's own
processes (`Request.Yield`, `internal/checks/yield.go`): on macOS under
`taskpolicy -c utility -d throttle`, and elsewhere under `nice -n 10`, and as
before where neither program is there. The supervisor's run of `main_checks`
asks for it, and so does the one second run of a failing check there
(`internal/maincheck`). A check of a developer's change does not, because its
time is part of a run waiting on it.

The utility clamp was chosen over the background clamp, which protected the
tracker more on the copy, because the background clamp keeps a process to the
efficiency cores: a suite that takes about 23 minutes with every core would be
left a fraction of the machine, against its two-hour limit and the 43-minute
limit `make race` gives Go here. The run on main will take longer whenever the
machine is busy; how much longer has not been measured, because measuring it
means loading the live factory for half an hour.

What the copy shows is one caller at a time. On the live factory every call
also waits its turn behind the others, so if calls still take about three times
as long while the run on main runs, the line can fill again in that window. The
development manager's hour of readings should include 16:06 to 16:30 AKST.
