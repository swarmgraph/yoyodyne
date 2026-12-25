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
