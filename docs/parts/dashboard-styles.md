---
id: dashboard-styles
kind: part
title: 'Dashboard styles: the rules, colours and sizes every page is built from'
supports:
    - dashboard-design
covers:
    - internal/dashboard/assets
    - internal/machinedash/assets/*.css
    - internal/machinedash/assets/*.js
    - internal/machinedash/assets/*.html
checked_at: 267b1186acf3ad4b4efe0f8695a57a8cf8e93232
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
      changed: 7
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
evidence:
    - name: lists fold by their heading and show ten rows first
      passage: p0.3
      kind: judgment
      names: No check of main runs these tests, so read them. In internal/dashboard/browser/tests, folding.spec.js holds each main page list named in lists.js to one button in its heading, and rows.spec.js to ten rows and then Show all. In document-page.spec.js, the test that each list of the impact panel shows ten rows covers that panel. The code is foldList in internal/dashboard/assets/dashboard.js, and tenRows and foldingHeading in document.js.
    - name: the view of every work item shows 100 rows at a time
      passage: p0.3
      kind: judgment
      names: Look at pageOf in internal/dashboard/assets/work-items.js, and at the test in internal/dashboard/browser/tests/work-items.spec.js that a hundred rows are drawn at a time. No check of main runs that test.
    - name: the heading of each folding list carries its count
      passage: p0.3
      kind: judgment
      names: 'No test holds every heading to a count. Look at the words given to each call of foldList, foldShownList and foldedList in internal/dashboard/assets/dashboard.js, and of foldingHeading in document.js: each has to include how many rows the list holds.'
status: active
revision: 7
changed:
    action: amended
    by: architect
    at: 2026-12-31T02:25:27.166258Z
    reason: 'Rule 3 said the view of every work item was still to be built. It is built: at main b75f047bb, pageOf in internal/dashboard/assets/work-items.js draws 100 rows at a time. The rule''s meaning does not change. Names the evidence for that rule, which had none. No other rule changes. No test was run. Part of correcting the documents whose built marks or text are wrong (yoyodyne-hczrn).'
    outcomes:
        - passage: p0.3
          outcome: wording-only
approved:
    policy: approvals.designs
    revision: 7
    by: harness
    at: 2026-12-31T02:25:27.166258Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 301, for document-301.1 under the automatic approval policy
---
# Dashboard styles

Part of: overview > dashboard

## What the part does

Every page the dashboard serves is built from the colours and sizes listed here, and from the state words, card edges and parts listed in [Dashboard state words, card edges and parts](dashboard-state-words-and-parts.md). A new or changed page element uses the part that does its job. Where none does, the change adds one to the list there and says why none would do.

The operator asked for this document on December 28, 2026. Its tables began as those he saw then, checked at main 63920daee2d2. On December 29, 2026 three of its lists moved to the document under it, with no entry dropped, because page changes add to them and this document was nearly at its size limit. The reasons for the rules are in [the dashboard design](../designs/dashboard-design.md#rules-for-the-page) and [the document page's design](../designs/document-tree-as-the-specification.md#7-the-document-page).

A run or review of a page file is handed this, [the lists under it](dashboard-state-words-and-parts.md) and [the dashboard part](dashboard.md) above it.

### Colours

A page uses the name, never the value.

| Name | Light | Dark | Used for |
|---|---|---|---|
| `ink` | #1b1f24 | #e8eaed | text |
| `ink-soft` | #3d444d | #c5cad1 | supporting text |
| `muted` | #5c6470 | #9aa3ad | notes, small labels, a document the filter keeps only for one below it |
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
| `held` | #7a5a00 | #e6c46a | amber: waiting, slowed |
| `held-paper` | #fbf3dc | #2f2915 | behind held work |
| `landed` | #1f6f43 | #7dcf9a | green: landed, done, current |
| `landed-paper` | #e7f4ec | #1a2d22 | behind landed work |
| `shade` | #14181e, 45% | the same | over the page, behind a window |

Chart lines have their own colours, in `backlog.js` and `delivery.js`. Each line has its own dash and point shape, and every chart a table of its figures under it.

### The six type sizes

Each is in rem, so it follows the size the reader chose, and is named by its pixels at the usual setting.

| Name | For |
|---|---|
| `--size-13` | small labels, state words, identifiers |
| `--size-14` | notes, details, tables, the lines about a document |
| `--size-16` | ordinary text, card titles, the document's text on a narrow window |
| `--size-18` | section headings, the document's text on a wide window, its third headings |
| `--size-22` | the page's name, a document's second headings |
| `--size-30` | large figures, a document's title |

Code inside a sentence takes that sentence's size. The largest is 30 because a browser test holds a document's title to at least 1.6 times the size of its text.

### The six gaps

`--gap-2`, `--gap-4`, `--gap-8`, `--gap-12`, `--gap-16` and `--gap-24`, named and written the same way.

### State words

The shape of a state word, its five colours and every state that gets each are in [the list of state words](dashboard-state-words-and-parts.md#state-words). The change that adds a state adds it there.

### Left edges of cards

What a double, a dotted and a solid edge mean, and which colour an edge takes, are in [the list of left edges](dashboard-state-words-and-parts.md#left-edges-of-cards).

### Type, corners and widths

- The computer's own typeface is for almost everything. The one with letters of one width is for identifiers, paths and commands. Georgia is only for the lines about a document, so they are not taken for its text.
- Corners: 10 pixels for panels, menus and messages (`--radius`); 8 for cards inside a panel; 6 for buttons and fields; 4 for boxed words.
- Widths: main pages 76rem, the document page 96rem, a list 48rem, a window over the page 46rem (the one behind What the states mean is 67rem, so that its picture fits at its own size, and its words keep to 46rem), an epic card 75 characters, a document's text 66 characters. Below 640 pixels labels move above their values. Below 900 the document page shows one column at a time.

### The parts

Every part a page uses, what it is for and its style names are in [the list of parts](dashboard-state-words-and-parts.md#the-parts). The change that adds a part adds it there.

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
3. A list folds one way: its heading is the button and carries the count. A list over ten rows shows ten, then Show all. The one exception is the view of every work item: it shows 100 rows at a time, with a button for the next 100.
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

- [Dashboard state words, card edges and parts](dashboard-state-words-and-parts.md), under this one, lists the words that show a state with the colour of each, what the left edge of a card means, and every part a page uses with its style names.
- [The dashboard part](dashboard.md) says what the server does, and holds the rules on access, tokens and acts.
- [The dashboard design](../designs/dashboard-design.md) sets the front page's sections, their order and the reasons for its rules. [Every work item and its state](../designs/every-work-item-and-its-state.md) sets the order once the view of work items is on the front page. Rule 17 changes neither order.
- [The document tree as the specification](../designs/document-tree-as-the-specification.md) sets what the document page shows.

## Where its code is

In `internal/dashboard/assets`, `dashboard.css` holds the styles every dashboard page uses, and `page-words.js` the words for stored values with the colour of each, and the colour of each label on a document. The document script holds the colours of its own states. The page across factories has its own in `internal/machinedash/assets`.

### Rules not built yet

The change that builds a rule takes its line off this list, and corrects the tables above and [the lists of state words, edges and parts](dashboard-state-words-and-parts.md).

The list is empty: every rule is built on the dashboard's own pages.

## How to test it

`make test` runs the page tests under Node; `make dashboard-browser` runs the browser tests at both window sizes.

| Rules | The test |
|---|---|
| 3, 4 and 9 | tests of folding and ten rows, moments without a zone, and nothing running off the page |
| 8, 15 and 16 | `styles_test.go` reads the page files: only the named colours, type sizes and gaps, no label in capitals or spaced letters, and the contrast of each text and background pair in both schemes |
| 13 and 14 | `page-words.test.js`: every value in the table of words has one of the five colours. `state-words.spec.js`, in the browser: the one shape, and each card's edge |
| 10, 11 and 12 | `buttons.spec.js`, in the browser, on every page and panel: a button with no style is quiet and a panel has at most one solid one; heights at 390 pixels; the three looks, and the contrast of a button's words in each, in both schemes |
| 6 and 17 | browser tests: no movement when less motion is asked for; the line at the foot |

The reviewer judges rules 1, 2, 5 and 7, helped by the page copies saved with its tests.

## Known traps

- The space beside each sidebar on the document page is also the strip it is dragged by: both are `--gap-24` and change together.
- The width of an epic card is worked out from the gap between cards: both name `--gap-16` and change together.
- The backlog chart's two colours for more and fewer are chart colours too, so the test allows them.
