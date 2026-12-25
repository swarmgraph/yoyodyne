# yoyodyne-ifd.428.126.4.44: what still made listings of open and ready work run past 10 seconds on December 25

All times are Pacific (PST), on December 25, 2026. Measured from the
harness's own record of every tracker call (`tracker-calls` in the product's
state), counted the way maintenance counts it (`liveListings`,
`internal/maintain/trackerlimits.go`): a listing of open or ready work is slow
when its caller waited more than 10 seconds for the answer, its wait for its
turn behind the harness's other calls included.

This follows [the second diagnosis of slow listings](yoyodyne-ifd-428-126-4-43-slow-listings.md),
whose fix landed at 02:08, and the director's watch reading each factory every
five minutes instead of every minute (yoyodyne-fu9h9), which the factory's
watch took up at about 09:48. From then on the record names who ran each
`yoyo status`.

## The hour the item asks for is not over yet

The work item asks for one hour measured with the five-minute reading in place.
At 10:06, when this was written, it had been in place for 18 minutes. What
there is:

| Window | Listings | Over 10 seconds | Slowest | Store held by the harness's calls |
| --- | --- | --- | --- | --- |
| 08:00 to 09:00, watch reading every minute | 189 | 13 | 19.7 s | not counted |
| 09:00 to 10:00, watch reading every minute until 09:48 | 178 | 11 | 16.8 s | 2,348 s of 3,600 (65%) |
| 09:48 to 10:06, five-minute reading in place | 54 | 5 | 16.5 s | 833 s of 1,080 (77%) |

The five slow listings since 09:48, each with its caller as the record names it:

| At | Waited for its turn | bd's own time | Process | Made for | Listing |
| --- | --- | --- | --- | --- | --- |
| 09:50:17 | 10.4 s | 1.2 s | `yoyo work --watch` | not named | work ready to start |
| 09:51:48 | 13.9 s | 0.9 s | `yoyo dashboard` | not named | work ready to start |
| 09:51:49 | 14.8 s | 1.7 s | `yoyo dashboard` | not named | work not closed |
| 09:57:17 | 8.5 s | 2.2 s | `yoyo status` | yoyo director dashboard | work not closed |
| 09:57:20 | 10.7 s | 1.2 s | `yoyo status` | yoyo director dashboard | work ready to start |

## What the records show

**Every one of them was slow because it waited, not because it ran long.** bd
ran each listing for 0.9 to 2.2 seconds. Each waited 8 to 15 seconds behind four
to six other calls, most of them single-item or batched reads of 2 to 4 seconds
each. The same holds of the 24 slow listings between 08:00 and 10:00: bd's own
time was 0.8 to 7.8 seconds, the wait 2.6 to 14.8.

**The watch now reads every five minutes, as built.** Its readings since 09:48
began at 09:49:08, 09:54:34 and 10:00:10.

**The director's one dashboard now makes most of the status readings.** While a
page of it is open, it reads every factory with a whole `yoyo status` once the
last reading has been drawn and 30 seconds have passed (`RefreshSeconds`,
`internal/machinedash/trees.go`; `again`, `internal/machinedash/assets/machinedash.js`),
which is what [the design of the one dashboard](../../designs/one-dashboard.md)
says: "read every 30 seconds while a page is open and never kept". A reading
takes 20 to 50 seconds, so this factory was read for it about once every 60 to
90 seconds: ten readings between 09:48:42 and 10:00:17, against the watch's
three. Each reading made 4 to 7 tracker calls holding the store 2.5 to 18
seconds. In those 18 minutes its readings held the store for 119 seconds, about
420 seconds an hour, which is what the watch's once-a-minute readings cost
before (about 445 seconds of status's batched and single reads in the hour from
09:00). So while a page of the one dashboard is open, the five-minute reading's
saving is given back in full, and two of the five slow listings since 09:48
were the one dashboard's own.

**What else holds the store.** From 09:48 to 10:06 the store was held 833
seconds: by the factory's watch for its own work with no caller named (207),
the Lead Product Manager's conversation (155), the one dashboard's status
readings (119), the architect's recurring pass (59), the factory's own
dashboard (55) and `yoyo item` (51). In the hour from 09:00, 38% of the store's time
was batched reads of named items (709 calls), 55% of them made by `yoyo status`
and the watch with no caller named; one item, the dashboard and read model
feature (yoyodyne-ifd.432), was read on its own 173 times, by `yoyo status`
(74), the watch (46 with no caller named and more for recurring passes) and the
factory's dashboard (22). These are the levels of parents the reading of the
development manager's decisions to wait reads in every status reading and every
pull (`endWaits`, `internal/readmodel/holds.go`), already halved by the second
diagnosis's fix. The watch's own calls with no caller named held the store 778
seconds in that hour.

## The cause of what remains

The store is held one call at a time, so a listing waits for every call asked
before it. Above about two thirds of the hour held, the waits pass 10 seconds;
that was so from 09:00 to 10:00. The largest single source of status readings
since 09:48 is the director's one dashboard, reading every factory about once a
minute while a page is open, because its design says to read every 30 seconds
after the last reading. That interval is the one dashboard design's decision,
not this item's, so no code is changed here: the architect decides whether the
one dashboard reads less often, or draws its home page from the watch's latest
reading (which the director design rejected in section 2 for being up to five
minutes old).

## Evidence still missing

- One whole hour with the five-minute reading in place, measured as above,
  from 09:48 onward.
- Which part of the remaining load is the one dashboard's, in an hour when no
  page of it is open, to tell its share from the watch's and the pulls'.

## The whole hour, 14:06 to 15:06

Measured the same way, once the item was released after the architect's
ruling on how often the one dashboard reads (yoyodyne-xsqfu) and its build
(yoyodyne-47vxq.4) landed on main at 14:17.

**200 listings, 23 over 10 seconds, the slowest 29.5 seconds.** The store was
held 2,398 seconds of the 3,600 (67%) by 1,809 calls.

| At | Waited for its turn | bd's own time | Process | Made for | Listing |
| --- | --- | --- | --- | --- | --- |
| 14:07:33 | 7.4 s | 2.8 s | `yoyo status` | the director's watch | work not closed |
| 14:10:37 | 8.4 s | 2.4 s | `yoyo work --watch` | not named | work not closed |
| 14:10:59 | 8.9 s | 2.0 s | `yoyo status` | yoyo director dashboard | work not closed |
| 14:14:27 | 15.9 s | 1.1 s | `yoyo status` | yoyo director dashboard | work ready to start |
| 14:14:28 | 17.0 s | 2.0 s | `yoyo status` | yoyo director dashboard | work not closed |
| 14:14:37 | 8.9 s | 1.4 s | `yoyo work --watch` | not named | work ready to start |
| 14:15:19 | 7.5 s | 2.7 s | `yoyo status` | yoyo director dashboard | work not closed |
| 14:15:39 | 11.9 s | 1.8 s | `yoyo work --watch` | the architect's recurring pass | work not closed |
| 14:15:50 | 7.9 s | 2.2 s | `yoyo work --watch` | the architect's recurring pass | work not closed |
| 14:28:38 | 8.1 s | 3.1 s | `yoyo work --watch` | the architect's recurring pass | work not closed |
| 14:34:03 | 7.0 s | 3.0 s | `yoyo status` | the director's watch | work not closed |
| 14:34:22 | 13.7 s | 1.5 s | `yoyo work --watch` | not named | work ready to start |
| 14:42:59 | 11.8 s | 2.0 s | `yoyo work --watch` | not named | work not closed |
| 14:44:59 | 7.8 s | 2.3 s | `yoyo status` | yoyo director dashboard | work not closed |
| 14:49:25 | 7.2 s | 3.9 s | `yoyo work --watch` | the architect's pass on designs asked for | work not closed |
| 14:52:59 | 12.4 s | 1.9 s | `yoyo work --watch` | the program manager's recurring pass | work ready to start |
| 14:53:01 | 14.3 s | 3.0 s | `yoyo work --watch` | the program manager's recurring pass | work not closed |
| 14:55:50 | 11.9 s | 4.1 s | `yoyo work --watch` | not named | work not closed |
| 14:56:20 | 22.3 s | 3.8 s | `yoyo work --watch` | not named | work not closed |
| 14:56:27 | 27.1 s | 2.4 s | `yoyo work --watch` | not named | work ready to start |
| 14:56:47 | 18.4 s | 2.9 s | `yoyo work --watch` | not named | work not closed |
| 14:57:04 | 18.9 s | 2.0 s | `yoyo status` | yoyo director dashboard | work ready to start |
| 14:57:06 | 20.9 s | 6.3 s | `yoyo status` | yoyo director dashboard | work not closed |

By caller: the factory's watch with no caller named 8, the one dashboard 7,
the architect's passes 4, the program manager's pass 2, the director's watch 2.

**Every one was slow from waiting, as before.** bd ran each for 1.1 to 6.3
seconds; each waited 7 to 27 seconds for its turn.

**The one dashboard was still reading as it did before its fix.** It made 62
status readings of this factory in the hour, one every 40 to 60 seconds, and
they held the store 472 seconds (20%), the largest share of any one caller
after the watch's own unnamed work (799 seconds). The fix that has it hold its
readings for five minutes had landed at 14:17, but the one dashboard last
restarted at 13:20 and the factory's watch at 11:14, so neither was running a
build that carries it. Reading every five minutes, it would make about 12
readings an hour, about 380 seconds less, which takes the store from 67% held
to about 56%.

**The tracker itself ran slower at busy minutes.** The middle call took 0.5
seconds in the quietest five minutes and 1.2 to 1.8 seconds in the busiest
(14:05 to 14:20, 14:40). From 14:55:30 to 14:57:10 every call took 3 to 6
seconds, so the queue lengthened and the five slowest listings of the hour
fell in those two minutes. Only two of the machine's heavy checks ran in the
hour, so they do not account for it; the machine's load was 33 on 16 cores at
14:28.

**What the watch reads that it need not.** Two repeated readings on every pull
do no work:

- Each decision held back from carrying out has its reason written on its item
  with each item it names given its title, and that reading showed every word
  with a hyphen in it from the tracker, one call a word, repeats included
  (`carryOutWaitReason`, `internal/orchestrator/schedulingwait.go`). The held
  re-run of the agents guide split (yoyodyne-zr90) says "1 re-run(s) … this
  re-run", so every pull asked the tracker twice for an item named `re-run`,
  which does not exist: 38 calls in the hour, 39 seconds.
- The stopped runs of two items closed in September, the release workflow's
  notes (yoyodyne-ifd.436.4) and the dashboard's render test
  (yoyodyne-ifd.141.5), are read three times on every pull, with no write
  after them: 114 calls, 115 seconds. The record of calls fits the carry-out
  finding on each pull that recovering them no longer applies and, finding its
  note already on the item, recording nothing more, so the next pull asks
  again (`recoverySettled` and `recordNoLongerApplies`,
  `internal/orchestrator/recoveryapplicability.go`); this was read from the
  code and the call record, not confirmed by a test.

## What this item changes

The reading of a held decision's reason now asks about each word once, and
all of them in one listing where the tracker can read several items at once
(`beads.Client.ItemsAsListed`), which leaves out a word it holds no item under.
A held decision costs the store at most one call a pull for its reason rather
than one a word. For the held re-run above that is one call a pull in place of
two, about 19 calls and 20 seconds an hour today: small beside the one
dashboard's share, but it is the part of the remaining load that is a defect in
code this item may change.

## What is left, and whose it is

- **The one dashboard's build.** Most of what this hour shows is the one
  dashboard reading every factory about once a minute on a build from before
  its fix. Nothing is changed for it here: the fix is on main and takes effect
  when the one dashboard and the watch move onto a build carrying it. Measure an
  hour after that to see what remains.
- **The September items read every pull.** Storing that a recovery about an
  older run no longer applies, so the next pull does not ask again, is a new
  record of settled work, which needs the architect's ruling first
  (the invariant on new waiting records). It is named here as work to admit,
  not built.
- **The tracker slowing at busy minutes.** The record of tracker calls does not
  say what else the machine was doing at 14:56; the evidence missing is the
  machine's load and the store's size, minute by minute, beside the calls.
