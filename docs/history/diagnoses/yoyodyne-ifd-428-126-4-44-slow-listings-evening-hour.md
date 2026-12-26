# yoyodyne-ifd.428.126.4.44: the hour of listings from 21:00 to 22:00 PST on December 25, and why the one dashboard still read every minute

All times are Pacific (PST), on December 25, 2026. This follows
[the whole-hour diagnosis for this item](yoyodyne-ifd-428-126-4-44-slow-listings-whole-hour.md)
and counts the same way: from the harness's record of every tracker call
(`tracker-calls` in the product's state), a listing of open or ready work is
slow when its caller waited more than 10 seconds for the answer, its wait for
its turn included (`liveListings`, `internal/maintain/trackerlimits.go`). The
director's watch was reading every five minutes throughout.

## The hour, 21:00 to 22:00

**189 listings, 20 over 10 seconds, the slowest 34.1 seconds.** The store was
held 2,680 seconds of the 3,600 (74%) by 2,720 calls.

| At | Waited for its turn | bd's own time | Process | Made for |
| --- | --- | --- | --- | --- |
| 21:19:48 | 8.7 s | 1.5 s | `yoyo reconcile` | yoyo reconcile |
| 21:48:10 | 13.7 s | 3.8 s | `yoyo work --watch` | not named |
| 21:48:29 | 15.3 s | 2.8 s | `yoyo work --watch` | not named |
| 21:48:37 | 8.7 s | 2.2 s | `yoyo status` | the director's watch |
| 21:48:39 | 10.9 s | 1.5 s | `yoyo status` | the director's watch |
| 21:48:54 | 22.2 s | 3.2 s | `yoyo work --watch` | not named |
| 21:49:24 | 12.6 s | 2.6 s | `yoyo work --watch` | not named |
| 21:49:44 | 10.4 s | 1.5 s | `yoyo work --watch` | the development manager's recurring pass |
| 21:49:53 | 13.9 s | 3.3 s | `yoyo reconcile` | yoyo reconcile |
| 21:50:26 | 7.8 s | 2.6 s | `yoyo reconcile` | yoyo reconcile |
| 21:53:26 | 9.6 s | 1.5 s | `yoyo work --watch` | not named |
| 21:53:46 | 8.6 s | 1.8 s | `yoyo work --watch` | not named |
| 21:56:02 | 22.6 s | 2.3 s | `yoyo status` | yoyo director dashboard |
| 21:56:05 | 24.9 s | 7.1 s | `yoyo status` | yoyo director dashboard |
| 21:57:15 | 28.0 s | 2.5 s | `yoyo forge-check` | yoyo forge-check |
| 21:57:17 | 30.6 s | 3.5 s | `yoyo forge-check` | yoyo forge-check |
| 21:58:18 | 8.6 s | 1.5 s | `yoyo status` | the director's watch |
| 21:59:48 | 25.0 s | 2.3 s | `yoyo work --watch` | not named |
| 21:59:53 | 28.0 s | 1.4 s | `yoyo slack` | not named |
| 21:59:54 | 29.4 s | 2.2 s | `yoyo slack` | not named |

By caller: the factory's watch with no caller named 8, `yoyo reconcile` 3,
the director's watch 3, the one dashboard 2, `yoyo forge-check` 2, Slack 2.

**Every one was slow from waiting, as before.** bd ran each for 1.4 to 7.1
seconds; each waited 7.8 to 30.6 seconds for its turn.

## The cause: the one dashboard still read every factory about once a minute

The one dashboard made **56 status readings** of this factory in the hour, one
every 40 to 80 seconds, holding the store **808 seconds (30%)**, as much as the
factory's own watch (821 seconds). The director's watch made 10, one every five
to six minutes, holding it 198 seconds.

The dashboard's rule for when a held reading falls due
(`statusAgain`, `internal/machinedash/server.go`) read it again after one
minute whenever the reading found **any** factory out of Working or Idle. On
this machine that is every reading: the minecraft factory has been Stopped
since 09:21 on December 23, and context-conductor is kept in the earlier home,
which it never leaves (`director/alerts.json`). So the five-minute hold built
under yoyodyne-47vxq.4 never applied, whatever build the one dashboard ran.

The director's watch reads again after one minute only on the reading that
**first** finds a factory out of Working or Idle, and every five minutes while
it stays so (`Watch.schedule`, `internal/director/watch.go`). The design for
the one dashboard (section 7) rules that it reads a factory no more often than
the watch, and says the one-minute re-read is so a stop shows about a minute
after it is first seen; the dashboard's rule broke that ruling for as long as
any factory stayed stopped.

## What this item changes

The watch's rule is now one function in the director, `FirstSeenOut`, and both
the watch and the one dashboard judge by it. A held status reading falls due
one minute after it ended only where it failed, or where it finds a factory in
a state worth telling that the reading before did not; otherwise five minutes,
a factory that stays stopped and one in the earlier home included. With the
machine as it stood, the one dashboard makes about 12 readings an hour rather
than 56, about 640 seconds less of the store's time, taking it from 74% held to
about 56%. `TestAFactoryThatStaysStoppedIsReadAgainAfterAMinuteOnceAndThenEveryFiveMinutes`
in `internal/machinedash/held_test.go` holds this, and fails on the old rule.

## What is left, and what evidence is missing

- **The factory's watch was running a build from 11:14.** It still read an item
  named `re-run` 27 times in the hour, which the reading fixed by the earlier
  change for this item (on main since about 16:56) no longer does, and it read
  the two September items with stopped runs 78 times. A factory scheduler on an
  eleven-hour-old build keeps fixes that have landed from taking effect.
- **`yoyo document` names no caller.** Eighteen `yoyo document` processes held
  the store 343 seconds (13%) in the hour, mostly reading 50 items at a time,
  and the record of calls does not say who started them. That is the evidence
  missing to say whether they are needed.
- **The busy minutes.** Most slow listings fell between 21:48 and 21:50 and
  between 21:56 and 22:00, when several callers' readings met. As in the whole
  hour diagnosis, the machine's load beside the calls is not recorded.
