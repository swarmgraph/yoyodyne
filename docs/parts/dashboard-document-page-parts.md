---
id: dashboard-document-page-parts
kind: part
title: 'Dashboard parts for reading a document: the tree, the labels, the passages and the conversation beside the text'
supports:
    - dashboard-design
covers:
    - internal/dashboard/assets/document.html
    - internal/dashboard/assets/document.js
    - internal/dashboard/assets/document-filter.js
    - internal/dashboard/assets/documents.html
    - internal/dashboard/assets/documents.js
checked_at: b2e56ba1735a931cce28ccaa1881262d4de665b9
built: built
parent: dashboard-state-words-and-parts
passages:
    - id: p0.1
      at: rules-that-must-hold/1
      words: A change that adds an element only these
      changed: 0
    - id: p0.2
      at: rules-that-must-hold/2
      words: The rules on how a part looks and
      changed: 0
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2027-01-01T21:14:54.005057Z
    reason: 'yoyodyne-7i1g6: the list of dashboard state words and parts will be about 40 bytes under its size limit once the Workflow page''s role filter (yoyodyne-xqbok) and box panel (yoyodyne-7i1g6.2) have landed, as report-f8bad7ba7c62cca5ca3bc047664e85a0 says, so the next page change could not add its row. The 17 rows and three traps that only the pages for reading documents use get a document of their own, copied unchanged from main b2e56ba17. The next revision of the list, once this lands, takes its copies out and links here. Read at b2e56ba17; no test was run.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2027-01-01T21:14:54.005057Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 572, for document-572.1 under the automatic approval policy
---
# Dashboard parts for reading a document

Part of: overview > dashboard > dashboard-styles > dashboard-state-words-and-parts

## What the part does

This lists the parts that only the page of one document, and the Design Documents page that lists them all, are built from, with the style names of each. A new or changed element on those two pages uses the part here that already does its job, or one from [the list for every page](dashboard-state-words-and-parts.md#the-parts) above this.

The rows were taken from that list on January 1, 2027, because page changes add to it and it was nearly at its size limit. While that list still holds a copy of a row here, a change to the row changes both.

A run or a review of a file of those two pages is handed this document and the three above it: the list for every page, [Dashboard styles](dashboard-styles.md) with the rules, and [the dashboard part](dashboard.md) with its rules on access.

### The parts

| Part and its use | Style names |
|---|---|
| Document tree: the document being read is bold on a tint | `reader-tree-list`, `tree-entry`, `tree-caret` |
| Document kept in the tree by the filter for one below it, or because it is being read: its name in quieter text, and the one being read says in a grey state word that it does not match | `tree-quiet` |
| Count in few words, such as `2 under it, 5 unsettled in all`, in both document trees; its whole sentence shows under the pointer or the keyboard. No other count has a sentence behind it | `tree-counts`, `tree-heard` |
| One-line note in the document tree, for a problem or an open edit: a button that opens to its sentence. A folding list has a count and rows, and this has neither | `fold` with `tree-short`, `tree-problem`, `tree-open`, `tree-whole` |
| Edge you drag, or move by arrow keys | `sidebar-width` |
| Title of a document, once, with its kind | `document-heading` (an id), `document-kind` |
| Labels under a document's title: state words on a line of their own, always seen. The title holds only its name and kind, and the lines about a document can be folded. The one for the operator to approve opens where he does it, so it is underlined. After how much is built stand, in plain words, how many agreed passages have each word, and the state word May be out of date | `document-labels`, `item-open` |
| Epics of a document, one line each under its labels: the title as a link, its state word and its count of pieces landed, the same for one nobody has named. An epic's card holds far more than a document's page has room for, and a label has no link and no count | `document-epics` |
| How much of a document is built, in one short word by its name in the tree beside the text: a state word with its whole phrase under the pointer or the keyboard. A count has no colour, and the whole phrase leaves too little room for the name | `state-word` with `tree-mark`, `tree-heard` |
| Lines about a document: one line that says how much is unsettled, how it stands against the code unless it is only planned, and how many passages have a thread, and opens to the rest. A folding list's heading names one list, and this sums up several lines | `reading-about`, `fold` with `about-switch`, `about-lines`, `reading-threads` |
| Passage, its marks and its menu | `passage`, `passage-mark`, `passage-thread-mark`, `passage-actions`, `passage-menu`, `passage-menu-about` |
| How much of an agreed passage is built, beside Agreed on a document partly built. What it rests on shows under it, under the pointer or the keyboard. A state word has one edge for every state, and these are told apart by theirs: solid for Built, dashed for Partly built, dotted for Planned, and only a line beneath for Not known yet | `passage-word` and its `passage-word-` name, `tree-heard` |
| Small button by highlighted words, which opens that menu and says where the words are too many to send. It lies over the text and takes no room in it, which a passage's own button does | `highlight-actions` |
| Mark of an edit kept and not submitted; the conversation's marker opens a thread, and this one opens the edit | `passage-edit-mark` |
| What came of an edit, said beside the sidebar's button; the notices at the text's foot are hidden behind the sidebar on a phone | `side-edits`, `side-edit` |
| Side panel entry: when, what, then detail | `record-area`, `view-entries`, `view-entry` |
| Conversation: yours right and tinted, theirs left | `thread-area`, `thread-messages`, `thread-step`, `thread-spinner` |

The filter menu on both pages, the buttons, the fields, the notices and the state words are in the list for every page.

## Rules that must hold

1. A change that adds an element only these two pages use, and that no present part fits, adds its row to the list here in that same change, and the row says why no present part would do. A change that removes such a part takes its row out. A part that any other page uses belongs in the list for every page, and so does every state word.

The rules on how a part looks and behaves are [in Dashboard styles](dashboard-styles.md#rules-that-must-hold), and are not repeated here.

## What it connects to

- [Dashboard state words, card edges and parts](dashboard-state-words-and-parts.md) holds the state words with the colour of each, the left edges of cards, and the parts for every page.
- [The document tree as the specification](../designs/document-tree-as-the-specification.md) sets what the page of a document shows.
- [The design for messages sent from a document page](../designs/messages-sent-from-a-document-page.md) sets the steps of a message in the conversation.

## Where its code is

In `internal/dashboard/assets`, `document.html` and `document.js` are the page of one document, `documents.html` and `documents.js` the Design Documents page, and `document-filter.js` the filter both use. The styles are in `dashboard.css` beside them, with those of every other page, so a change to that file alone is handed the list for every page and not this one.

## How to test it

`make dashboard-browser` runs the browser tests in `internal/dashboard/browser/tests`. Those for these parts are `document-page.spec.js`, `documents.spec.js`, `document-labels.spec.js`, `document-epics.spec.js`, `document-words.spec.js`, `document-filter.spec.js`, `document-highlight.spec.js`, `document-threads.spec.js` and `document-conflicts-and-edits.spec.js`. No test compares the list here with the pages, so a reviewer checks that a new part has its row.

## Known traps

- The marker beside a passage, which says Thread and how many messages it holds, is not a state. It is a button that opens the thread, and its double box tells it from Agreed without colour. Its other lines, such as No reply yet, Answer on its way and Words not sent, are plain words in the same box, with no colour of their own.
- The mark of an edit, which says Your edit and then not submitted, sending or not known if sent, is a button in the same double box and also has no colour of its own. It stands under the marker, by the count of the marker's lines (`data-marker-lines`), so a line added to the marker needs its height in the style file for both.
- The marker stands in a margin at the right of the text where the text's column is at least 38rem wide, and under its passage where it is narrower. The column's width decides this, not the window's, because the two sidebars take room from the text.
