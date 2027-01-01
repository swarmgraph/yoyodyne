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
checked_at: 5bcf6a77f49f0145d707cf558ad3252bb2237398
built: built
parent: dashboard-styles
passages:
    - id: p0.1
      at: rules-that-must-hold/1
      words: A change that adds a state, or an
      changed: 1
    - id: p0.2
      at: rules-that-must-hold/2
      words: The rules on how a state, an edge
      changed: 0
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2027-01-01T23:03:29.287221Z
    reason: 'yoyodyne-7i1g6: second half of the split that report-f8bad7ba7c62cca5ca3bc047664e85a0 asked for. The 17 rows and three traps that only the pages for reading documents use are on main in dashboard-document-page-parts, so their copies come out of this list, which links down to it. Rule 1 says where the row of such a part goes, as the rule of the new list already does. The opening no longer says Dashboard styles holds a copy, because that document already points here. Every other row is as on main 5bcf6a77f. The box panel piece (yoyodyne-7i1g6.2) changes the row for the picture of who hands work to whom and adds one after it; two unchanged rows stand between that and the rows removed here. No test was run.'
    outcomes:
        - passage: p0.1
          outcome: wording-only
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2027-01-01T23:03:29.287221Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 598, for document-598.1 under the automatic approval policy
---
# Dashboard state words, card edges and parts

Part of: overview > dashboard > dashboard-styles

## What the part does

This lists what the dashboard's pages are built from: the words that show a state and the colour of each, what the left edge of a card means, and the parts the pages use with their style names. A new or changed page element uses the part here that already does its job.

[Dashboard styles](dashboard-styles.md) above it holds the rules, and the named colours, type sizes and gaps. The lists have a document of their own because page changes add to them, and Dashboard styles was nearly at its size limit. They were taken from it on December 29, 2026.

The parts that only the pages for reading documents use are in a list under this one, [Dashboard parts for reading a document](dashboard-document-page-parts.md). They were moved there on January 1, 2027, when this list was nearly at its own size limit.

A run or a review of a page file in `internal/dashboard/assets` or `internal/machinedash/assets` is handed this document, Dashboard styles, and [the dashboard part](dashboard.md) with its rules on access.

### State words

A state word is one box: the page's ordinary typeface at `--size-13`, semibold, in ordinary letters, with a solid 1 pixel edge and 4 pixel corners. Edge and word are in the state's colour, on its paper colour. A long one wraps inside one whole box. The style names are `state-word` and one for the colour: `tone-working` is blue, `tone-waiting` amber, `tone-wrong` red, `tone-landed` green and `tone-plain` grey. `pageWords.stateWord` makes one.

| Colour | What it means | States that get it |
|---|---|---|
| Blue | being worked on, and moving | every stage of a run in hand; a turn in flight; an item being worked on; an approved change on its way to landing; a new version of a document on its way, with its step; a document being built now; a program manager or an epic that is working; a message being answered |
| Amber | waiting or slowed, with nothing wrong | a run nothing is working on now, or held for a limit; an item marked as taken by hand; waiting on a decision by anyone but the operator; slowed; a program manager blocked by others only; an epic blocked outside the factory; a document or an agreed passage that is partly built; how much is built, where that may be out of date; a document that disagrees with another document, needs review, is kept waiting, is held until epic mode ends, or is kept by the operator's answer; a report not yet handled; partly met; could not tell; a possible conflict; an edit with no outcome yet; open work based on an older revision of its passage or serving a removed one; a message on its way |
| Red | wrong or stopped, or waiting on the operator | not working; stalled; stopped; a run with no process behind it; a run that is blocked rather than asleep; a wait GitHub has decided that nothing has taken up; a program manager behind on its passes; an epic out of budget; a document behind the code; a document whose mark for how much is built could not be read; a critical report not yet handled; not met; failed; a description found out of date; anything that could not be read; anything that waits on the operator, a new version of a document for him to approve included; a message not sent, not known if sent or not answered |
| Green | landed, done or current | finished; merged; delivered; a document or an agreed passage that is built; a document current against its code; verified; passed; satisfied, with evidence; an answered message |
| Grey | says nothing good or bad | not started, ready or held back; deferred; closed with no merge recorded; cancelled; an epic nobody has named, whether not started, started or closed; cleanup after finished work; a document that is planned, or does not state how much of it is built; an agreed passage that is planned or not known yet; a document that covers no code; not checked; checked as a description only; the other outcomes of an edit; the word Agreed beside a passage |

Where two rows fit, what waits on the operator is red; otherwise the state's own words decide.

### Left edges of cards

| Edge | Means |
|---|---|
| Double | waits on the operator, and nothing else |
| Dotted | waits on anything other than the operator, even if on the operator too |
| Solid | everything else |

The edge takes the colour of the card's first state word, and is neutral on a card with none. On the Design Documents page that is how much of the document is built. Every card in "Waiting on you" is red and double, a role's decision that needs the operator's hand included. The style names are `edge-yours` (double) and `edge-waits` (dotted). The thin neutral lines beside a quotation, an agreed passage, a message, a grouped line and a branch of the tree state nothing.

### The parts

| Part and its use | Style names |
|---|---|
| Page header: which factory, how fresh, the other pages | `brand`, `observed`, `freshness-stale`, `header-links`, `page-link` |
| Main button: the one act a panel is for. Each question on a list of them is a panel of its own, and its act is Approve | `main-button` |
| Quiet button, outlined: every other choice, and ways out | the plain `button` |
| Button that stays chosen, such as one of two views or the summary's period: tinted, bold and underlined | any `button` with `aria-pressed`; `document-view-switch` and `summary-periods` set two side by side |
| Button that is off while its act is sent: dashed and grey, and the one pressed adds "(sending…)" to its words. It keeps the keyboard's focus | `aria-disabled`, set by `pageWords.turnOff` |
| Icon button: hides a sidebar; its name shows on hover | `tree-switch` |
| Text that opens something: a title, a work item's name in any panel, or a count | `item-open`, `grouping-open` |
| Field: its label above, in bold | `reader-search`, `backlog-controls`, `work-items-sort`, `check`, `workflow-roles` |
| Box a person writes more than a line in | the plain `textarea` |
| Reason box, under a decision | `decide-form`, `decide-actions` |
| Panel: title, grey line, content | `panel`, `panel-head`, `panel-note` |
| A panel's four states | `section-loading`, `section-error`, `section-empty`, `section-ready` |
| Line at the foot naming the front page's empty sections; present notes sit in a panel | `empty-sections` |
| Reading mark; error and what to do | `reading-line`, `pulse`; `problem`, `remedy` |
| Notice, above what it affects | `summary-stopped`, `banner`, `stale`, `degraded` |
| Outcome of an act, under its buttons, on a document's page too. In the decisions window it stands below the window's states, so it stays beside the words saying nothing else waits; what became of a decision while it was open is said the same way, above it | `decide-outcome`, `decide-refused` |
| Answers a role's question offers, one to choose, each a whole line to press. A button acts at once and a filter menu ticks several, and here one is chosen and read again before it is sent | `decide-choices`, `decide-choice` |
| What will be sent, in one grey line above the button that sends it. An outcome says what was done, and this says what has not been | `decide-sends` |
| Floating notice: the text changed while being read | `reading-notice` |
| State word | `state-word` and its `tone-` name |
| Card, in one column; only epics sit side by side | `cards`, `card`, `held`, `epic-card`, `document-entry` |
| Line of plain words above the work items: the developer slots taken and what is under way. It states facts and warns of nothing, so it is no notice | `under-way` |
| Work item row, in columns no present part has | `work-items-table`, `work-item-bars` |
| Heading over a group of work item rows, with their number; a folding list's heading is a button, and these rows stay in one table | `work-items-heading` |
| Filter menu: boxes to tick, with counts no present part has. The list of work items and both lists of documents use it, the documents' with a line saying what is shown and a button that clears it. The end of that line opens the names of the documents that could not be told | `work-items-menu`; `document-filter`, `work-items-says`, `document-filter-untold` |
| Small label, then plain words | `figure-row`, `card-field` |
| Choices on a work item's card, each with what follows from it. It is a plain list inside one field: a folding list hides its rows, and a panel is for something the reader acts on | `card-choices` |
| Document being published, one line of a folding list. It is no work item, so it has no state word, bars or row in that table | `publishing` |
| Folding list, open unless it is history | `fold`, `list-head`, `show-all` |
| Detail behind a line: run numbers, stop causes | `detail-toggle`, `detail-lines` |
| Window over the page; Escape, Close or a click outside shuts it | `popup`, `popup-card`, `popup-head`, `grouping-items` |
| Picture of the states and their moves, in a window over the page. No present part holds a picture. It keeps its own size and its box scrolls sideways, and the lists under it say the same in words. The picture is `states.svg`, with the light and dark colours of the page | `states-picture`; `states-dialog`, `states-words` |
| Picture of who hands work to whom, whose arrows are pressed; a checked box has a tick. Nothing is pressed in the pictures of a run's steps and of the states, which is a file | `workflow-picture`, `workflow-still` |
| Bar that stays at the top while a path is followed, with the arrow chosen in words. Its buttons are off where there is nowhere to go. No other part stays in sight | `workflow-follow`, `workflow-steps`, `workflow-choices` |
| Arrows as buttons under each box's name, and the outline in plain lines; a folding list hides rows | `workflow-list`, `workflow-outline` |

The document tree, the labels under a document's title, the marks beside a passage and the conversation are in [the list of parts for reading a document](dashboard-document-page-parts.md#the-parts).

## Rules that must hold

1. A change that adds a state, or an element no present part fits, adds its row to the lists here, in that same change. For a new part, the row says why no present one would do. A change that removes a state or a part takes its row out. The row of a part that only the pages for reading documents use is in [the list under this one](dashboard-document-page-parts.md#rules-that-must-hold) instead.

The rules on how a state, an edge or a part looks and behaves are [in Dashboard styles](dashboard-styles.md#rules-that-must-hold), and are not repeated here.

## What it connects to

- [Dashboard styles](dashboard-styles.md) holds the rules, the colours, the sizes and gaps, and the list of [rules not built yet](dashboard-styles.md#rules-not-built-yet).
- [Dashboard parts for reading a document](dashboard-document-page-parts.md), under this one, lists the parts only the page of one document and the Design Documents page use: the tree, the labels, the passages and the conversation beside the text.
- [The dashboard part](dashboard.md) holds the rules on access, tokens and acts.
- [The design for messages sent from a document page](../designs/messages-sent-from-a-document-page.md) sets the steps of a message, whose colours are in the list of state words.

## Where its code is

The styles are in `internal/dashboard/assets/dashboard.css`. The words for stored values, and the colour of each, are in `page-words.js` beside it, with the colour of each label on a document. The words of those labels come from `internal/doccoverage/labels.go`. The document script, `document.js`, holds the colours of its own states. The page across factories has its own style file, script and page in `internal/machinedash/assets`, and uses none of these style names today.

## How to test it

`make test` checks in `page-words.test.js` that every value in the table of words has one of the five colours, and that every label on a document and every word beside a passage has one. `make dashboard-browser` checks the one shape of a state word and the edge of each card in `state-words.spec.js`. The browser tests for the document pages are named in [the list under this one](dashboard-document-page-parts.md#how-to-test-it). No test compares the lists here with the pages, so a reviewer checks that a new state or part has its row.

## Known traps

- A row in the list of parts names the styles a page uses, not every style in the file. A style name missing from it may be a detail of a part that is listed.
- `dashboard.css` holds the styles of every page, so a change to that file alone is handed this list and not the one for reading documents. Look there before adding a part to a document page.
