# yoyodyne-ifd.428.126.4.44: one whole hour of listings of open and ready work on December 25, after the director's five-minute reading

All times are Pacific (PST), on December 25, 2026. This follows
[the first diagnosis for this item](yoyodyne-ifd-428-126-4-44-slow-listings.md),
which measured 18 minutes and asked for one whole hour. It counts the same way:
from the harness's record of every tracker call (`tracker-calls` in the
product's state), a listing of open or ready work is slow when its caller
waited more than 10 seconds for the answer, its wait for its turn included
(`liveListings`, `internal/maintain/trackerlimits.go`).

## The hour, 14:06 to 15:06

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
