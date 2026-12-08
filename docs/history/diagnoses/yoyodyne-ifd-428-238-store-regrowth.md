# yoyodyne-ifd.428.238: what the tracker store regrew from after its November 19 rebuild

All times are Pacific (PST). Measured on a copy of the live store taken at
02:35 PST on November 29, 2026, with `dolt` 2.7.6 and bd 1.1.2. The live store
was 646 MB on disk at that moment; the copy read 625 MB.

## What the 646 MB is

The store was rebuilt from its export at 05:31 PST on November 19 and came back
at about 15 MB. Since then:

- **Old versions, about 580 MB.** The store keeps every version of every row.
  It took 20,554 commits between the rebuild and the copy, one for each bd write
  (19,251 updates, 597 creates, 448 closes, 249 link changes). Dolt folds them
  into a new file each day, and those files are almost all of the store: 75 to
  82 MB a day from November 20 to 23, and 28 to 48 MB a day from November 24 to
  28.
- **Today's data, about 65 MB.** The `events` table alone, loaded into an empty
  store, takes 54 MB. bd writes one row to it for every update, holding the whole
  item as it was before the update, notes included, and the fields that changed.
  Its 25,598 rows hold 631 MB of text before compression. An item whose notes are
  long costs most: the slow-listings item (yoyodyne-ifd.428.126.4.24), with
  223 KB of notes, has 412 such rows taking 92 MB. The items themselves are
  47 MB of text. The export carries none of the `events` table, so a rebuild
  drops it along with the old versions.

## What the writes were

Each update was compared with the version before it (`dolt_diff_issues`,
20,027 modified rows):

| What the update changed | Updates |
| --- | --- |
| only the reason kept on an item for why it has not started | 9,482 |
| notes appended | 6,246 (and about 640 more beside another change) |
| the revision a closed item landed on, set and cleared again | 1,405 |
| a claim (assignee and its marker) | about 870 |
| the item's cost figures | about 490 |
| status alone | 452 |

8,164 of the 9,482 reason changes were the one reason "left for another
developer slot". It named the slot that walked past the item and the item that
slot took, so each time a slot that prefers labels started a different item,
the reason changed on every ready item it had walked past, and each one was a
tracker read, a write, a commit, and an `events` row carrying a copy of the whole
item. Of those rewrites, 4,903 changed only the item named as taken, and nearly
all the rest changed only which slot and label were named. The item that changed
most (yoyodyne-ifd.433.65) had its reason rewritten 70 times in ten days with
nothing about it changing.

The daily figures line up with this. From November 20 to 23 the reason was
rewritten 1,600 to 2,300 times a day and the store grew about 85 MB a day. From
November 24 to 28 it was rewritten 60 to
350 times a day and the store grew about 35 MB a day, most of it from notes.

The revision a closed item landed on was set and cleared 1,287 times on
November 21 alone. That was the close the tracker refused for an item waiting on
unfinished work, which is no longer asked (`internal/orchestrator/conversationlanding.go`);
it was 1 to 3 times a day after November 23.

## What changes

The tracker keeps a reason for "left for another developer slot" that stays the
same while the item waits: it no longer names the slot or the item the slot
took. The scheduler's own report of the pull still names both, as it did. A ready
priority 0 item no slot's labels cover is still named in its kept reason, which
stays the same while it waits too, so status still says how long it has waited.
`TestKeptReasonStaysTheSameWhileAPreferringSlotTakesOtherWork` runs two pulls in
which a preferring slot takes a different item each time and fails if the kept
reason changes between them.

## What stays

Notes are appended by rule and are not reduced here. Each write's copy of the
whole item in `events`, and the old version every commit keeps, are what bd does
for every write; the store-size design's rebuild from the export, due at 1 GB,
is what removes them. At the rate of November 24 to 28 the store reaches 1 GB
around December 9, and the rebuild then brings it back near the 15 MB it came to on November 19.
