---
id: dashboard-styles
kind: part
title: 'Dashboard styles: the rules, colours, sizes, state words and parts every page is built from'
supports:
    - dashboard-design
covers:
    - internal/dashboard/assets
    - internal/machinedash/assets/*.css
    - internal/machinedash/assets/*.js
    - internal/machinedash/assets/*.html
checked_at: 7c462a125ec0b2c84b6fc568e6fdeb0afad8a0a9
built: partly built
parent: dashboard
passages:
    - id: p0.1
      at: rules-that-must-hold/1
      words: A state is a word. Colour and edge
      changed: 0
    - id: p0.2
      at: rules-that-must-hold/2
      words: Nothing claims more than was read. A total
      changed: 0
    - id: p0.3
      at: rules-that-must-hold/3
      words: 'A list folds one way: its heading is'
      changed: 3
    - id: p0.4
      at: rules-that-must-hold/4
      words: 'A time is written one way: the reader''s'
      changed: 0
    - id: p0.5
      at: rules-that-must-hold/5
      words: Work is named by its title. The number
      changed: 0
    - id: p0.6
      at: rules-that-must-hold/6
      words: Movement only means waiting, and stops for a
      changed: 0
    - id: p0.7
      at: rules-that-must-hold/7
      words: A panel is always in one of four
      changed: 0
    - id: p0.8
      at: rules-that-must-hold/8
      words: A colour is one of the named ones,
      changed: 0
    - id: p0.9
      at: rules-that-must-hold/9
      words: A page works at 390 pixels wide with
      changed: 0
    - id: p0.10
      at: rules-that-must-hold/10
      words: A solid button is only for the one
      changed: 0
    - id: p0.11
      at: rules-that-must-hold/11
      words: Anything to tap is at least 24 pixels
      changed: 0
    - id: p0.12
      at: rules-that-must-hold/12
      words: Every button has a hover, a pressed and
      changed: 0
    - id: p0.13
      at: rules-that-must-hold/13
      words: A state word has one shape, in blue,
      changed: 0
    - id: p0.14
      at: rules-that-must-hold/14
      words: 'A card''s left edge has one meaning: double'
      changed: 0
    - id: p0.15
      at: rules-that-must-hold/15
      words: Type and gaps come from six named sizes
      changed: 0
    - id: p0.16
      at: rules-that-must-hold/16
      words: Small labels are in ordinary letters, not spaced
      changed: 0
    - id: p0.17
      at: rules-that-must-hold/17
      words: On the front page, sections with nothing in
      changed: 0
    - id: p0.18
      at: rules-that-must-hold/18
      words: What a change is held to. A new
      changed: 0
status: active
revision: 4
changed:
    action: amended
    by: architect
    at: 2026-12-29T06:00:59.920687Z
    reason: 'yoyodyne-7ij4v: the header now names the page files this document is for, so a run or a review of one is handed it without the work item naming it. It waited until every running service was on a build that also hands over each part above the closest one (yoyodyne-p0bo6); since 21:43 PST on December 28, 2026 all of them run build 110c486da, which contains it. The files of the page across factories are named by kind rather than by folder, because the dashboard part names that folder and two parts may not name the same one. No rule changes.'
approved:
    policy: approvals.designs
    revision: 4
    by: harness
    at: 2026-12-29T06:00:59.920687Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 23, for document-23.1 under the automatic approval policy
---
# Dashboard styles

Part of: overview > dashboard

## What the part does

Every page the dashboard serves is built from the parts, colours and sizes listed here. A new or changed page element uses the part that already does its job. Where none does, the change adds the new part to the table below and says why no present one would do.

The operator asked for this document on December 28, 2026, and its tables are the ones he was shown that day, checked at main 63920daee2d2. The reasons behind the rules are in [the dashboard design](../designs/dashboard-design.md#rules-for-the-page) and [the document page's design](../designs/document-tree-as-the-specification.md#7-the-document-page).

It covers the page files in `internal/dashboard/assets` and `internal/machinedash/assets`. A run or a review of a page file is handed this document and [the dashboard part](dashboard.md) above it, with its rules on access.

### Colours

A page uses the name, never the value.

| Name | Light | Dark | Used for |
|---|---|---|---|
| `ink` | #1b1f24 | #e8eaed | text |
| `ink-soft` | #3d444d | #c5cad1 | supporting text |
| `muted` | #5c6470 | #9aa3ad | notes, small labels |
| `paper` | #f6f6f3 | #131619 | the page behind everything |
| `panel` | #ffffff | #1b1f24 | panels, fields, menus |
| `panel-inset` | #f1f2ee | #22272d | cards and boxes inside a panel |
| `rule` | #d9dde3 | #2f353d | dividers, panel edges |
| `rule-strong` | #aab1ba | #4a525c | edges of fields and quiet buttons |
| `accent` | #1f5f8b | #7db6e0 | blue: main button, running work, focus ring |
| `accent-ink` | #174a6d | #a9cfec | links, item titles |
| `accent-paper` | #e6f0f7 | #1c2a36 | chosen, selected, your own message |
| `attention` | #a12f2f | #ff8a8a | red: wrong, or waiting on you |
| `attention-paper` | #fbeeee | #2f1c1c | behind an error |
| `held` | #7a5a00 | #e6c46a | amber: waiting, slowed, example data |
| `held-paper` | #fbf3dc | #2f2915 | behind held work |
| `landed` | #1f6f43 | #7dcf9a | green: landed, done, current |
| `landed-paper` | #e7f4ec | #1a2d22 | behind landed work |

Chart lines have their own colours, in `backlog.js` and `delivery.js`. Each line also has its own dash and point shape, and every chart has its figures in a table under it.

### The six type sizes

Each is written in rem, so it follows the size the reader chose. The name says its pixels at the usual setting.

| Name | For | Present sizes that become it |
|---|---|---|
| `--size-13` | small labels, state words, identifiers | 0.78, 0.8 and 0.82rem |
| `--size-14` | notes, details, tables, the lines about a document | 0.85, 0.86, 0.88, 0.9 and 0.92rem; the 0.8em and 0.84em on the document page |
| `--size-16` | ordinary text, card titles, the document's text on a narrow window | 0.95, 0.98 and 1rem |
| `--size-18` | section headings, the document's text on a wide window, its third headings | 1.05, 1.1 and 1.125rem; 1.15em |
| `--size-22` | the page's name, a document's second headings | 1.35rem; 1.4em |
| `--size-30` | large figures, a document's title | 1.8rem; 1.8em |

Code inside a sentence takes the size of the text around it. The largest is 30 because a document's title has to be at least 1.6 times the size of its text, which a browser test checks.

### The six gaps

| Name | Present gaps that become it |
|---|---|
| `--gap-2` | 0.1 and 0.15rem |
| `--gap-4` | 0.25, 0.3 and 0.35rem |
| `--gap-8` | 0.4, 0.5 and 0.6rem |
| `--gap-12` | 0.75rem |
| `--gap-16` | 1 and 1.25rem |
| `--gap-24` | 1.5rem |

### State words

A state word is one box: the page's ordinary typeface at `--size-13`, in ordinary letters and semibold, with a solid edge 1 pixel wide and corners of 4 pixels. The edge and the word are in the state's colour, on its paper colour. A long one wraps inside its box. The style name is `state-word`, with one more name for the colour. Until that is built, some state words are fully round.

| Colour | What it means | States that get it |
|---|---|---|
| Blue | being worked on, and moving | every stage of a run in hand; a turn in flight; an item being worked on; an approved change on its way to landing; a program manager or an epic that is working; a message being answered; Answer on its way |
| Amber | waiting or slowed, with nothing wrong | a run nothing is working on now, or held for a limit; waiting on a decision by anyone but the operator; slowed; a program manager blocked on its own questions; an epic blocked outside the factory; a document that needs review, is kept waiting, or is held until epic mode ends; partly met; not settled; an edit with no outcome yet; open work based on an older revision of its passage or serving a removed one; a message on its way |
| Red | wrong or stopped, or waiting on the operator | not working; stalled; stopped; a run with no process behind it; a run that is blocked rather than asleep; a wait GitHub has decided that nothing has taken up; a program manager behind on its passes; an epic out of budget; a document that needs update; not met; anything that could not be read; anything of the operator's; a message not sent, not known if sent or not answered |
| Green | landed, done or current | finished; merged; delivered; a current document; verified; satisfied, with evidence; an answered message |
| Grey | says nothing good or bad | not started, ready or held back; deferred; closed with no merge recorded; cancelled; cleanup after finished work; a document that covers no code; proposed, partly built and built; not checked; checked as a description only; the other outcomes of an edit; the word Agreed beside a passage |

Where two rows fit, what waits on the operator is red, and otherwise the state's own words decide. A new state is added here in the change that adds it.

### Left edges of cards

| Edge | Means |
|---|---|
| Double | waits on the operator, and nothing else |
| Dotted | waits on anything other than the operator |
| Solid | everything else |

The edge takes the colour of the card's first state word. So a role's conversation loses its double edge, a program manager behind on its passes becomes solid red, and each dashed left edge becomes solid or dotted by the table. The thin neutral lines beside a quotation, an agreed passage, a message and a branch of the tree are not card edges, and state nothing.

### Type, corners and widths

- The computer's own typeface is for almost everything. The one whose letters are all the same width is for identifiers, paths and commands. Georgia is only for the lines about a document, so they are not taken for its text.
- Corners: 10 pixels for panels, menus and messages (`--radius`); 8 for cards inside a panel; 6 for buttons and fields; 4 for boxed words.
- Widths: main pages 76rem, the document page 96rem, a list 48rem, a window over the page 46rem, an epic card 75 characters, a document's text 66 characters. Below 640 pixels labels move above their values. Below 900 the document page shows one column at a time.

### The parts

| Part and its use | Style names |
|---|---|
| Page header: which factory, how fresh, the other pages | `brand`, `observed`, `freshness-stale`, `header-links`, `page-link` |
| Main button: the one act a panel is for | `button` |
| Quiet button: every other choice, and ways out | `decide-quiet`, `switch-token-button` |
| Pick one of two views; the chosen one is tinted, bold and underlined | `document-view-switch` |
| Icon button: hides a sidebar; its name shows on hover | `tree-switch` |
| Text that opens something: a title, or a count | `item-open`, `grouping-open` |
| Field: its label above, in bold | `reader-search`, `backlog-controls`, `check` |
| Box a person writes more than a line in | the plain `textarea` |
| Reason box, under a decision | `decide-form`, `decide-actions` |
| Panel: title, grey line, content | `panel`, `panel-head`, `panel-note` |
| A panel's four states | `section-loading`, `section-error`, `section-empty`, `section-ready` |
| Line at the foot naming the front page's empty sections; every present note is inside one panel | `empty-sections` |
| Reading mark; error and what to do | `reading-line`, `pulse`; `problem`, `remedy` |
| Notice, above what it affects | `summary-stopped`, `banner`, `stale`, `degraded` |
| Outcome of an act, under its buttons | `decide-outcome`, `decide-refused` |
| Floating notice: the text changed while being read | `reading-notice` |
| State word; the present names become the last | `phase`, `held-state`, `manager-status`, `document-state`, `passage-mark`, `state-word` |
| Card, in one column; only epics sit side by side | `cards`, `card`, `held`, `epic-card`, `document-entry` |
| Work item row, in columns no present part has | `work-items-table`, `work-item-bars` |
| Filter menu: boxes to tick, with counts no present part has | `work-items-menu` |
| Small label, then plain words | `figure-row`, `card-field` |
| Folding list, open unless it is history | `fold`, `list-head`, `show-all` |
| Detail behind a line: run numbers, stop causes | `detail-toggle`, `detail-lines` |
| Window over the page; Escape, Close or a click outside shuts it | `popup`, `popup-card`, `popup-head`, `grouping-items` |
| Document tree | `reader-tree-list`, `tree-entry`, `tree-caret` |
| Edge you drag, or move by arrow keys | `sidebar-width` |
| Lines about a document | `reading-about` |
| Passage, its marks and its menu | `passage`, `passage-actions`, `passage-menu` |
| Side panel entry: when, what, then detail | `record-area`, `view-entries`, `view-entry` |
| Example data, in a dashed amber box that says so | `example-area`, `example-heading` |
| Conversation: yours right and tinted, theirs left | `thread-area`, `thread-messages`, `thread-step`, `thread-spinner` |

### Wording

Say who acts next and what happens then. Never show a stored value as it is stored.

| Write | Not |
|---|---|
| Nothing waits on you. | No pending operator actions. |
| Waiting for GitHub's checks since 13:40 PST. | `status: ci_wait` |
| at least $191.53 | $191.53, with a gap in the records |
| 1 record could not be read | 0 |
| List the 6 items | Click here |

## Rules that must hold

1. A state is a word. Colour and edge repeat the word and never stand in for it.
2. Nothing claims more than was read. A total with a gap says "at least". A figure nobody could read says so, and is never zero.
3. A list folds one way: its heading is the button and carries the count. A list over ten rows shows ten, then Show all. The one exception is the view of every work item, once built: it shows 100 rows at a time, with a button for the next 100.
4. A time is written one way: the reader's own zone, named, with no seconds, and the day only when it is not today.
5. Work is named by its title. The number follows, smaller, and never stands alone.
6. Movement only means waiting, and stops for a reader who asked for less motion.
7. A panel is always in one of four states: reading, could not be read, nothing to show, or its content. It is never blank. An error says what happened, then what to do.
8. A colour is one of the named ones, so that light and dark both work. Text has a contrast of at least 4.5 to 1 in both. Chart lines, and the colours a reader's own system forces, are the only others.
9. A page works at 390 pixels wide with no sideways scroll, and from the keyboard, with a focus ring that can be seen.
10. A solid button is only for the one act a panel is for. Every other button is outlined or underlined text, and a button with no style of its own comes out quiet.
11. Anything to tap is at least 24 pixels tall on a phone.
12. Every button has a hover, a pressed and a focus look.
13. A state word has one shape, in blue, amber, red, green or grey, and its colour agrees with the edge of its card.
14. A card's left edge has one meaning: double only for what waits on the operator, dotted only for other waiting, and solid for everything else.
15. Type and gaps come from six named sizes each, with nothing under 13 pixels. A gap is the space between the things in a row, a column or a grid. A margin or padding that a change adds uses the same six where one fits.
16. Small labels are in ordinary letters, not spaced capitals.
17. On the front page, sections with nothing in them share one line at the foot, which names them. "Waiting on you" keeps its place. So does a section still being read, one that could not be read, and one with a control that chooses what it shows, such as the summary's period or a filter. A section the product does not have is not named. When a section has something to show, it returns to its place in the recorded order.

**What a change is held to.** A new or changed element follows every rule whose styles exist, and one that breaks such a rule is a major problem in review. An element the change does not touch is not reported. A rule on the list of [rules not built yet](#rules-not-built-yet) holds for a new element only as far as the styles it needs are there. The page across factories uses none of the named colours or sizes today: a change to it follows these rules from now on, and restyling the rest of it is not asked for.

## What it connects to

- [The dashboard part](dashboard.md) says what the server does, and holds the rules on access, tokens and acts. A change to a page file is held to both.
- [The dashboard design](../designs/dashboard-design.md) sets the front page's sections, their order and the reasons for its rules. [Every work item and its state](../designs/every-work-item-and-its-state.md) sets the order once the view of work items is on the front page. Rule 17 changes neither order. It takes an empty section out of view and puts the one line after the last section. The view of work items has a filter, so it keeps its place.
- [The document tree as the specification](../designs/document-tree-as-the-specification.md) sets what the document page shows.

## Where its code is

The styles are in `internal/dashboard/assets/dashboard.css`, which every dashboard page uses. The words for stored values are in `internal/dashboard/assets/page-words.js`. The page across factories has its own small style file in `internal/machinedash/assets`.

### Rules not built yet

The change that builds a rule takes its line off this list, and brings the tables above up to date with what it built.

| Rules | Built by |
|---|---|
| 13, 14, 15 and 16 | the shared shape for state words, the edges, sizes and labels (yoyodyne-8a8zs.8) |
| 10, 11 and 12 | the dashboard's buttons (yoyodyne-8a8zs.7) |

The short counts in the document tree, and the one line that opens to the lines about a document, are built by the document page item (yoyodyne-8a8zs.9). It lists them among the parts.

## How to test it

`make test` runs the page tests under Node, and `make dashboard-browser` runs the browser tests at both window sizes. What a test can hold:

| Rules | The test |
|---|---|
| 3, 4 and 9 | tests exist for folding and ten rows, for moments without a zone, and for nothing running off the page |
| 8 and 15 | read the style file: no colour, type size or gap outside the named ones; work out the contrast of each pair of text and background in both schemes |
| 13 and 14 | every value in the page's table of words has one of the five colours; a card's edge has the colour of its first state word; only an entry of the operator's has a double edge |
| 16 | no style turns a label into capitals or spaces its letters |
| 6, 10, 11, 12 and 17 | browser tests: no movement when less motion is asked for; a button with no style is quiet and a panel has at most one solid one; heights at 390 pixels; the three looks; the line at the foot |

Rules 1, 2, 5 and 7 are judged by the reviewer, helped by the saved copies of the page in its tests.

## Known traps

- The space beside each sidebar on the document page is also the strip it is dragged by. Both are 1.5rem, so a change to one changes the other.
- The width of an epic card is worked out from the gap between cards. A change to that gap changes the sum.
- The shade behind a window over the page is a colour with no name today. The change that adds the test for colours gives it one.
- The backlog chart uses two colours for more and fewer beside its lines' colours. They are chart colours too, so the test allows them.
- The box that says Thread beside a passage is not a state. It opens something, and keeps its double box so that it is told from Agreed without colour.
