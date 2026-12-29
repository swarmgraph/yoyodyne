---
id: dashboard-state-words-and-parts
kind: part
title: 'Dashboard state words, card edges and parts: the lists a page change adds to'
supports:
    - dashboard-design
covers:
    - internal/dashboard/assets/*.css
    - internal/dashboard/assets/*.js
    - internal/dashboard/assets/*.html
    - internal/machinedash/assets/machinedash.css
    - internal/machinedash/assets/machinedash.js
    - internal/machinedash/assets/page.html
checked_at: 7973680351db3ef5b6151807b7a61c6de5cd8d56
built: built
parent: dashboard-styles
passages:
    - id: p0.1
      at: rules-that-must-hold/1
      words: A change that adds a state, or an
      changed: 0
    - id: p0.2
      at: rules-that-must-hold/2
      words: The rules on how a state, an edge
      changed: 0
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-29T17:28:22.578383Z
    reason: 'yoyodyne-5496l: replaces the copy waiting to be sent. The shared shape for state words (yoyodyne-8a8zs.8) changed three entries after that copy was written, and this takes its text as it stands in the merge queue at 7befa5043: a program manager is amber when blocked by others only, red covers anything that waits on the operator, and a dotted edge also covers a card that waits on the operator and someone else. Nothing else changes and no row is dropped.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-29T17:28:22.578383Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 90, for document-90.1 under the automatic approval policy
---
# Dashboard state words, card edges and parts

Part of: overview > dashboard > dashboard-styles

## What the part does

This lists what the dashboard's pages are built from: the words that show a state and the colour of each, what the left edge of a card means, and every part a page uses with its style names. A new or changed page element uses the part here that already does its job.

[Dashboard styles](dashboard-styles.md) above it holds the rules, and the named colours, type sizes and gaps. The lists were moved out of that document on December 29, 2026, because page changes add to them and it was nearly at its size limit.

A run or a review of a page file in `internal/dashboard/assets` or `internal/machinedash/assets` is handed this document, Dashboard styles, and [the dashboard part](dashboard.md) with its rules on access.

### State words

A state word is one box: the page's ordinary typeface at `--size-13`, in ordinary letters and semibold, with a solid edge 1 pixel wide and corners of 4 pixels. The edge and the word are in the state's colour, on its paper colour. A long one wraps inside one whole box. The style names are `state-word` and one for the colour: `tone-working` is blue, `tone-waiting` amber, `tone-wrong` red, `tone-landed` green and `tone-plain` grey. `pageWords.stateWord` makes one.

| Colour | What it means | States that get it |
|---|---|---|
| Blue | being worked on, and moving | every stage of a run in hand; a turn in flight; an item being worked on; an approved change on its way to landing; a program manager or an epic that is working; a message being answered; Answer on its way |
| Amber | waiting or slowed, with nothing wrong | a run nothing is working on now, or held for a limit; waiting on a decision by anyone but the operator; slowed; a program manager blocked by others only; an epic blocked outside the factory; a document that needs review, is kept waiting, is held until epic mode ends, or is kept by the operator's answer; a report not yet handled; partly met; not settled; an edit with no outcome yet; open work based on an older revision of its passage or serving a removed one; a message on its way |
| Red | wrong or stopped, or waiting on the operator | not working; stalled; stopped; a run with no process behind it; a run that is blocked rather than asleep; a wait GitHub has decided that nothing has taken up; a program manager behind on its passes; an epic out of budget; a document that needs update; a critical report not yet handled; not met; anything that could not be read; anything that waits on the operator; a message not sent, not known if sent or not answered |
| Green | landed, done or current | finished; merged; delivered; a current document; verified; satisfied, with evidence; an answered message |
| Grey | says nothing good or bad | not started, ready or held back; deferred; closed with no merge recorded; cancelled; cleanup after finished work; a document that covers no code; proposed, partly built and built; not checked; checked as a description only; the other outcomes of an edit; the word Agreed beside a passage |

Where two rows fit, what waits on the operator is red, and otherwise the state's own words decide.

### Left edges of cards

| Edge | Means |
|---|---|
| Double | waits on the operator, and nothing else |
| Dotted | waits on anything other than the operator, even if on the operator too |
| Solid | everything else |

The edge takes the colour of the card's first state word, and is neutral on a card with none. On the Design Documents page how much of a document is built comes first and says nothing good or bad, so the edge takes the colour of the word after it. Every card in "Waiting on you" is red and double, a role's decision that needs the operator's hand included. The style names are `edge-yours` for double and `edge-waits` for dotted. The thin neutral lines beside a quotation, an agreed passage, a message, a grouped line and a branch of the tree are not card edges, and state nothing.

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
| Line at the foot naming the front page's empty sections; present notes sit in a panel | `empty-sections` |
| Reading mark; error and what to do | `reading-line`, `pulse`; `problem`, `remedy` |
| Notice, above what it affects | `summary-stopped`, `banner`, `stale`, `degraded` |
| Outcome of an act, under its buttons | `decide-outcome`, `decide-refused` |
| Floating notice: the text changed while being read | `reading-notice` |
| State word | `state-word` and its `tone-` name |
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
| Passage, its marks and its menu | `passage`, `passage-mark`, `passage-actions`, `passage-menu` |
| Side panel entry: when, what, then detail | `record-area`, `view-entries`, `view-entry` |
| Example data, in a dashed amber box that says so | `example-area`, `example-heading` |
| Conversation: yours right and tinted, theirs left | `thread-area`, `thread-messages`, `thread-step`, `thread-spinner` |

## Rules that must hold

1. A change that adds a state, or an element no present part fits, adds its row to the lists here, in that same change. For a new part, the row says why no present one would do.

The rules on how a state, an edge or a part looks and behaves are [in Dashboard styles](dashboard-styles.md#rules-that-must-hold), and are not repeated here.

## What it connects to

- [Dashboard styles](dashboard-styles.md) holds the rules, the colours, the sizes and gaps, and the list of [rules not built yet](dashboard-styles.md#rules-not-built-yet).
- [The dashboard part](dashboard.md) holds the rules on access, tokens and acts.
- [The design for messages sent from a document page](../designs/messages-sent-from-a-document-page.md) sets the steps of a message, whose colours are in the list of state words.

## Where its code is

The styles are in `internal/dashboard/assets/dashboard.css`. The words for stored values, and the colour of each, are in `page-words.js` beside it. The Design Documents and document scripts, `documents.js` and `document.js`, hold the colours of their own states. The page across factories has its own style file, script and page in `internal/machinedash/assets`, and uses none of these style names today.

## How to test it

`make test` checks in `page-words.test.js` that every value in the table of words has one of the five colours. `make dashboard-browser` checks the one shape of a state word and the edge of each card in `state-words.spec.js`. No test compares the lists here with the pages, so a reviewer checks that a new state or part has its row.

## Known traps

- The box that says Thread beside a passage is not a state. It opens something, and keeps its double box so that it is told from Agreed without colour.
- A row in the list of parts names the styles a page uses, not every style in the file. A style name missing from it may be a detail of a part that is listed.
