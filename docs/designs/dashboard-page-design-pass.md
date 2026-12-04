---
id: dashboard-page-design-pass
kind: design
title: 'One design pass over the dashboard''s main page: one home for each figure, one way to fold a list, plain labels, one time format'
supports:
    - v1-goals
covers:
    - internal/dashboard/assets/shell.html
    - internal/dashboard/assets/dashboard.js
    - internal/dashboard/assets/dashboard.css
    - internal/dashboard/browser
    - internal/readmodel/mergequeues.go
checked_at: 9ec6d02c8db9b667b15f3ea90c5d97a9fc85e9b1
status: active
revisions:
    - action: created
      by: architect
      at: 2026-12-04T03:39:42.309462Z
      reason: 'yoyodyne-9515.2: the one design pass over the whole dashboard page the operator''s dashboard epic asks for, from his assistant''s eight-point review of December 3, 2026, checked against the page and read model code at 37f55be494cf. It sets the section order, one home for each figure, one folding control, ten rows on load, handed back merge queue entries leaving the waiting list, plain labels, one time format, and four ordered fix pieces sized to the work item size rule. Resent with one compound word reworded after the word check refused the first copy.'
    - action: amended
      by: architect
      at: 2026-12-04T07:14:23.798769Z
      reason: 'Reviewer report 733ad3f5 on yoyodyne-le39: piece 3 said it makes the section order check pass, but that check already passes on main because sections.json records today''s order. Piece 3 now says it changes the page and sections.json together and has no expected failure mark to remove. No other fix changes.'
    - action: amended
      by: architect
      at: 2026-12-04T22:27:50.185815Z
      reason: 'Reviewer report 5a8a0097 on the words-and-times fix (yoyodyne-jkn5): problem row headings open with an identifier because they show the read model''s sentence, and the report asked which design''s rule wins. This rules that the page design pass''s rule decides the heading: the heading is the item''s name from work_item_names, title first, and the read model''s sentence follows unchanged on the line under it, so the observability design''s rule that no page changes the read model''s words still holds. Only the paragraph on naming items by title changes; the rest of the Rules section is copied from main at 9ec6d02c.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-12-04T03:39:42.309462Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5061, for document-5061.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-12-04T07:14:23.798769Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5084, for document-5084.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-12-04T22:27:50.185815Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5165, for document-5165.1 under the automatic approval policy
---
# One design pass over the dashboard's main page

## What this is for

On December 3, 2026, at about 18:40 PST, the operator wrote: "The dashboard is a mess. Layout is bad, labels are wrong, some lists can be hidden with a carrot, others aren't." His assistant's review that day listed eight problems. This design is the one pass over the whole main page that the dashboard epic (yoyodyne-9515) asks for, as its piece for the design pass (yoyodyne-9515.2). It names the fixes, in order, each sized to the work item size rule.

It serves the plain-language goal in [the v1 goals](../product/goals/v1-goals.md): the harness's surfaces read clearly, boundaries are visible, and important findings stand out. It also serves the measure of useful work per hour of the owner's attention, because a page where his own decisions sit in the seventh section and are counted five different ways costs him time on every look.

It adds to [the observability and dashboard design](observability-and-dashboard.md), whose read model rules all stand: the read model builds every list and figure, and the page only presents them. Where that design lists the main page's sections, describes a top status band of tiles, and puts the summary first on the page, this design replaces those parts for the main page; a revision of that design pointing here is owed and follows this one. The Blocked list's groups and counting are [the Blocked list design](blocked-list-groups.md)'s, together with the revision of the Blocked list already under way in the Factory health epic (yoyodyne-vq6b); this design moves where the list sits and how it folds, and changes none of its counting. Every fix is checked by the browser tests in [the browser test design](dashboard-browser-tests.md).

## What the code holds today

Read at commit 37f55be494cf on main:

1. **Handed back entries never leave the merge queue list.** The read model counts an entry as finished only when it landed, was released, or was set aside (`Finished` in `internal/readmodel/mergequeues.go`). An entry handed back to its run or to the development manager stays among the open entries, is counted in the queue's open figure, and has no limit on how many show.
2. **The owner's own items are counted in five places:** the Needs a human tile, the decisions tile, the line under the pipeline, the Blocked list's first group, and the summary's decisions answer. The Blocked list, where each comes with its step, is the seventh section down.
3. **Four ways to fold:** the summary's Detail buttons, `details` elements for the Blocked groups and the cleanup group, label buttons that open a pop-up listing the items behind a figure, and lists that cannot be folded at all.
4. **Blocked sits inside the Problems section**, beside faults in the harness, and is headed by a count of lines.
5. **Landed, Running, Cost and held work are each shown several times:** Landed as a tile, a pipeline stage and the throughput section; Running as a tile, a pipeline stage and its own section; Cost as a tile and the spend section; held work as the Not startable tile, the Held back stage, and the Blocked list.
6. **Labels:** "Broken: part of the factory itself is not working", "Degraded: work still running, but slower or limited", "Leftovers of finished work", the freshness word "stale", raw stored values shown as words (run stages such as `integrating`, problem kinds, entry kinds), `>> Waiting on you: N <<`, and `(most)` after the largest pile.
7. **Three time formats:** hours, minutes and seconds with no day or zone (`clock`), a date with seconds and no zone (`dayAndClock`), and a date with the zone named (`localMoment`). Durations read `1h05m` and `3d04h`. Some headings open with a work item's identifier.
8. **Lists in narrow columns:** every list is a grid of columns at least 21rem wide, so on a wide screen it reads across before it reads down. An item's card shows a row for every field, many reading "not recorded".

## The page, in order

The main page holds these sections, top to bottom. This is the order `internal/dashboard/browser/sections.json` records once the fixes land:

1. **Waiting on you.** Every entry waiting on the operator with a step he can take now: the Blocked list's first group, moved here whole, each entry with its step and, for a decision the page can take, its Approve, Decline and Ask about it first buttons. Its heading carries the count. When nothing waits on him, it says "Nothing waits on you" in one line and takes no more room.
2. **Summary,** for today or the last 7 days, as the read model words it, without its decisions answer, because section 1 is that answer. `yoyo status` keeps printing all of its answers.
3. **Running now:** developer runs, conversations with a turn in flight, and idle developer slots.
4. **Where the work stands:** Admitted, Held back by what each waits on, and Startable. Running and Landed leave this section.
5. **Waiting on a decision:** the Blocked list's other groups, as the Blocked list design orders them. It is its own section, no longer inside Problems.
6. **Problems:** Not working, Stalled, Slowed, and Cleanup after finished work.
7. **Reports not yet handled:** the reports line and each addressee's line, which today sit in the band.
8. **Merge queues,** only where the product has one.
9. **Spend:** the two windows, each account's usage reading, and the links to the 30 days and to what the spend accomplished.
10. **What finished:** today and the last 7 days, the endings and stops by cause (today's Throughput section).
11. **Program managers.**
12. **The operator's interventions:** the day and the last four weeks, as the read model words them.
13. **MCP calls,** only where the product has made some.

The top status band and its tiles go. The page header holds the product name, when the page was last read, one link reading "Waiting on you: N" that moves to section 1, and the links to the backlog, delivery and Design Documents pages.

## Rules

**One home for each figure.** Each figure is shown in exactly one section: what waits on the operator in section 1 and the header link to it; runs in progress in section 3; held work in section 4 by what it waits on, and in section 5 by entry; landed work in section 10; cost in section 9. The summary may state a figure once as its headline for the period, as the observability design already holds it to equal the section's figure, and no other section repeats it. A section that needs to point at another figure says so with a link, not a count.

**One way to fold a list.** Every list on the main page, the Blocked groups and the cleanup group included, has one control to fold it: a button in its heading carrying `aria-expanded`, which hides or shows the list's rows and opens nothing else. `details` elements are replaced by this control. A control that folds never opens a pop-up. Lists open on load, except the groups the Blocked list design says open closed, and Cleanup after finished work, which also opens closed. The pop-up listing the items behind a figure stays, opened only by a link worded "List the N items", never by a heading or an arrow. The item card and the decisions window stay pop-ups.

**How much a list shows on load.** No list shows more than 10 rows when the page loads. Where it holds more, a button under it reads "Show all N" and shows the rest. A folded or expanded list stays as the operator left it across the page's regular rereading, until the page is reloaded.

**Merge queue entries leave the list once handed back.** The read model counts a handed back entry as one the queue has finished with, beside landed, released and set aside entries. It is no longer counted among the open entries and no longer shown among them. The queue shows its waiting entries, then at most the 3 that most recently left, each with how it left. The queue's heading says "N waiting to land; M left the queue". The work handed back is already shown where its run or its decision is, in sections 3 and 5. `yoyo status` follows the same answer, because it prints the same read model.

**Labels in ordinary words.** The problem kinds read: "Not working: a part of the harness is down, a task keeps failing, or a record cannot be read"; "Stalled: work that should be moving and is not"; "Slowed: work running slower or limited, including work held until the AI provider has capacity"; "Cleanup after finished work: on closed items, or cleanups handed to the development manager; none of it counts as stalled". The page header says "last read 14:05 PST, 3 minutes ago", and where a reading is behind it says "this reading is out of date" with why, never the bare word "stale". No stored value is shown as a word: run stages, problem kinds, entry kinds, queue modes and states pass through one table of words in the page script, and a Node test holds that table to the read model's list of values, so a new value with no words fails the test. `>>` and `<<` go; section 1's place and heading are what make it stand out. `(most)` goes; the largest pile is listed first.

**One time format.** Every moment on the page is said one way, in the reader's local zone with the zone named: "14:05 PST" for a moment today, "Dec 2, 14:05 PST" for one before. Seconds are never shown. Durations are said in words: "45 seconds", "12 minutes", "2 hours 5 minutes", "3 days 4 hours". The page has one function for each, replacing `clock`, `dayAndClock`, `localMoment` and `age`. The read model's own sentences are held to the same rule: a Go test renders the standing for every saved sample and fails on any moment written in UTC or without its zone.

**Items named by title.** A heading or a list line names a work item by its title first, with the identifier after it in smaller type; no heading opens with an identifier.

A problem row or a Blocked list entry whose sentence the read model wrote and which carries a work item, such as "yoyodyne-ifd.436.1 waits on the step \"signing-key\", which only a person can take: …", takes as its heading that item as the reading names it in `work_item_names`, title first with the identifier after it in smaller type. The read model's sentence is then shown whole, as the first line under the heading. The page changes no word of that sentence: the observability design's rule on work item references holds every page to the read model's words, and that rule is about where an identifier sits inside text, not about what a heading is built from, so putting the item's name above the sentence keeps both designs. An entry that carries no work item keeps its sentence as its heading. The read model names in `work_item_names` every work item a problem or a Blocked list entry carries, adding any it does not name today, so the page never puts a name together itself and falls back to the bare identifier only where the tracker could not be read.

Rewording the read model's own sentences so that none opens with an identifier was considered and is not part of this design: those sentences are what `yoyo status` and the Slack messages print as well, so changing them is wider than this page, and the heading above already stops any heading on the page from opening with an identifier.

**Lists read down.** A list is one column, read top to bottom, as wide as its section up to a comfortable line length of about 75 characters of text. Side by side columns are kept only where each holds a short figure, such as the spend windows and the windows of what finished.

**Cards open on what is recorded.** An item's card shows the fields that hold a value. The fields that do not are named together in one last line, "Not recorded: Target branch, Build on disk", rather than a row each.

## Alternatives rejected

- **Keeping the band of tiles as a short top summary.** It is the cause of most of the double counting: every tile repeats a section below it. The summary and the header link already give the first look.
- **Putting the summary first, as the observability design said.** The summary covers a period; what waits on the operator is what he can act on now, and it is the one thing on the page only he can move.
- **Native `details` elements for every list.** They cannot carry the count and the "Show all" control the same way in every browser, and the browser tests hold every list to one control with `aria-expanded`.
- **Dropping handed back entries from the queue's record.** The record is the queue's history and other code reads it; only what the read model counts as finished for showing changes.
- **Fixing the labels in the read model's sentences only.** Several of the words named above are written by the page script, not the read model, and the table of words for stored values is where a new value is caught.

## The fixes, in order

Each is sized to the work item size rule, about 300 to 600 changed lines of code and tests. The figures leave out the saved render copies under `internal/dashboard/testdata/renders`, which are regenerated rather than written and which every page change rewrites. Each fix changes `sections.json` where it moves a section, and removes the expected failure mark from every browser test it makes pass, as the browser test design requires. All of them change the page script, so they go one after another in this order, and none starts before the browser test pieces for the long sample and the first checks have landed.

1. **Merge queue entries and the read model's times (about 400 lines, Go).** A handed back entry counted as finished for showing; the queue's heading words; `yoyo status` output for the queue; the Go test failing on a moment in UTC or without its zone across every saved sample, and the read model sentences it finds corrected.
2. **One folding control, ten rows on load, one column (about 550 lines).** The heading button with `aria-expanded` on every list; the Blocked groups and the cleanup group moved off `details`; "Show all N"; folded and shown lists kept across rereading; the item pop-up opened only by "List the N items"; lists in one column; cards ending with one Not recorded line. It makes the browser checks for folding, rows on load, and nothing running off the page pass.
3. **The page order and one home for each figure (about 550 lines).** Waiting on you as section 1 with its steps and decision buttons; the band and its tiles removed; the header's link; Running and Landed removed from Where the work stands; Waiting on a decision as its own section; reports, usage readings and the operator's interventions moved to their sections; the summary's decisions answer not drawn on the page; `sections.json` updated to the order above. The section order check already passes on main, because the first checks piece (yoyodyne-le39) wrote `sections.json` with today's order, so there is no expected failure mark for it to remove. This fix changes the page and `sections.json` together, in the same change, and the section order check passes before and after it at both window sizes.
4. **Words and times on the page (about 350 lines).** The problem kind labels; the header's reading time and the out of date sentence; the table of words for stored values with its Node test; the one moment and one duration function; titles before identifiers in headings; `>>`, `<<` and `(most)` removed.

## How to tell the work is done

- On the `busy` and `long` samples, at both window sizes, `make dashboard-browser` passes with no test marked as expected to fail for a problem this design names.
- The page shows each of the counts named under one home for each figure in one section only; a reviewer can check this by searching the rendered `busy` sample for each figure's words.
- A merge queue with a handed back entry lists it, at most, among the 3 that most recently left, and never among those waiting.
- No moment on the page or in `yoyo status` is in UTC or lacks its zone, and none shows seconds on the page.
- None of the words named under labels in ordinary words appears on the page.
