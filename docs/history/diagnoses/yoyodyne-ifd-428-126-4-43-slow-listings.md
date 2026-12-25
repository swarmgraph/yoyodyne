# yoyodyne-ifd.428.126.4.43: why listings of open and ready work still ran past 10 seconds after the batched reads

All times are Pacific (PST). Measured from the harness's own record of every
tracker call (`tracker-calls` in the product's state), which on December 24 at
23:59 held the 48 hours from 23:00 on December 22: 120,412 calls, among them
8,733 listings of open or ready work, 564 of which took longer than their
10-second bound. Calls were placed in time by when bd started and how long it
ran; how long each waited before that is recorded with it.

This follows [the first diagnosis of slow listings](yoyodyne-ifd-428-126-4-24-slow-listings.md),
whose fixes made the harness's calls take turns at the store and read items in
batches with `bd list --id=…`.

## What the records show

**The listings were slow because they waited, not because they ran long.** Of
the 564, 401 waited more than 10 seconds for their turn before bd started; in
only 48 did bd itself run more than 10 seconds. No two of the harness's calls
ran at the same time in the whole 48 hours, so the line the calls take turns
in works. A listing waits when the store is busy, and it was busy:

| Hours | Store held by the harness's calls, per hour | Listings over 10 seconds |
| --- | --- | --- |
| 05:00 to 09:00 on Dec 24 | about 1,350 seconds | none |
| 13:00, 16:00 and 17:00 on Dec 24 | 2,970 to 3,110 seconds | 56, 55 and 39 of 140, 115 and 123 |

Above about two thirds of the hour, the waits grow steeply. In the worst hours
every call also ran slower: the middle listing ran 1.9 seconds against 0.4 in
the quiet hours, and a single-item read 2.6 seconds against 0.45.

**Who asked.** The slow listings were asked by `yoyo work --watch` (195),
`yoyo status` (234), Slack (47), the dashboard (39), the forge check (34),
reconcile (9) and conversations (6). Each was `bd list` of the work not closed
or `bd ready`.

**What held the store while they waited.** Over the 401 long waits, 8,182
seconds in all, the store was held for 4,383 seconds (54%) by batched reads of
named items (`bd list --id=…`): `yoyo status` 2,291, the watch 1,515, the
dashboard 212, the forge check 168, reconcile 127. Single-item `bd show` calls
by the watch held it for 1,057 seconds more, and the listings themselves for
most of the rest.

Three examples:

- 16:38 on Dec 24: the watch's listing of work not closed waited 96 seconds and
  ran 3. In that time the store was held by `yoyo status`'s batched item reads
  (38 seconds), reconcile's (27), the watch's own (16) and a `yoyo status`
  listing (12).
- 16:55 on Dec 24: a `yoyo status` listing of work not closed waited 37 seconds
  behind the watch's listing of every item (33 seconds), then ran 83 seconds
  with no other harness call running.
- 18:27 and 18:33 on Dec 24: two `yoyo status` listings each ran about 51
  seconds with no other harness call running.

## Where the batched reads came from

`yoyo status` ran about 132 times an hour around the clock, night hours
included, so it is machines asking rather than people: the director's watch
reads every factory with `yoyo status --json` once a minute, and the record
does not say what made the rest. Each reading made about 15 batched reads of
about 0.4 seconds each, and in the quiet hours those were 750 of the store's
1,350 busy seconds.

All 15 come from one place: the reading of the development manager's decisions
to wait (`endWaits`, `internal/readmodel/holds.go`, read ahead in
`internal/readmodel/waitreads.go`). It runs in every status reading and every
pull. With about a hundred held items it names about 210 items at its first
level — the held items and the work each waits on — then each level of their
parents. It read each level with `beads.Client.ShowMany`, which answers as
`bd show` would: after listing the items named, it lists every item they link
to, in one more call for each fifty, to give each link the linked item's
status and title. `endWaits` reads none of that. It needs an item's status, its
closed time and its parent, and the first listing carries all three. So about
half of the reads were for items nothing read.

## The fix

The waits reading now reads each level with `beads.Client.ItemsAsListed`, one
`bd list --id=…` for each fifty items, which gives each item its status, its
closed time and its own links as edges, and reads no linked items. A level of
210 items is five calls instead of about nine, and a status reading about eight
instead of about fifteen. The answers are the same, because nothing in the
waits reading looked at a link's status or title.

`TestStandingWaitsReadNoLinkedItems` (`internal/readmodel/waitreads_test.go`)
reads three standing waits over a tracker client whose items link to other
items: it asked four commands with the old read and asks two now, one for each
level, and every hold says what it said before.

## What this does not settle

- In the worst hours every call ran four to six times slower than in quiet
  ones, and some listings ran 50 to 83 seconds with no other harness call
  running. The record cannot say why: nothing from the harness held the store
  then, so it was the machine or a bd the harness did not start.
- About 70 of the 132 status readings an hour are made by something the record
  does not name, because `yoyo status` records no caller. Each still costs the
  store a few seconds, and the director reads every factory with a whole status
  reading once a minute.
- The watch's single-item reads (about 220 an hour in the worst hours, 2.6
  seconds each) and its listings of every item are untouched by this fix.
