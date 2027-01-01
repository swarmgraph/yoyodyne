---
id: running-the-dashboards-browser-tests
kind: guide
title: Running the dashboard's browser tests
covers:
    - scripts/dashboard-browser.paths
    - internal/dashboard/browser
    - internal/dashboard/fixtureserver
checked_at: 0e2b1aaa182c04aa823bee7df614f3266ea1b470
built: built
parent: running-the-checks
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-29T12:58:20.552109Z
    reason: The guide on running the checks is nearly at its size limit, and approved page changes have been sent back from the merge queue for it. The part on the dashboard's browser tests, which page changes keep adding to, becomes a guide of its own. Text is moved, no fact is dropped, and the long paragraph on the document page's tests is set out as a list.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-29T12:58:20.552109Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 53, for document-53.1 under the automatic approval policy
---
# Running the dashboard's browser tests

Part of: overview > checks > running-the-checks

For someone changing the dashboard's pages who needs to run the tests that open
them in a real browser. It answers what to install, which commands run the
tests, which samples they open, what each test file checks, what happens when a
test cannot run, and which run decides a change. [Running yoyo's
checks](developing-yoyo/running-the-checks.md) covers every other check, and
[the design](../designs/dashboard-design.md#browser-tests) says what these tests
check and why.

A change that adds or alters a browser test describes it here, under [what each
test file checks](#what-each-test-file-checks).
A file that answers the page's requests with `route.fetch` takes `test` from
`samples.js` rather than from Playwright. The page asks for its readings again on
a timer, and that `test` lets go of a request still on its way when a test ends,
which would otherwise fail a test that had passed.

The dashboard's [render tests](developing-yoyo/running-the-checks.md#what-a-checkout-needs-besides-go)
run the page's script against an imitation of a browser, so they never load the
stylesheet or lay the page out. The browser tests under
`internal/dashboard/browser` open the real page in Chromium, with no window, at
two sizes: a desktop window 1440 by 900 pixels and a phone window 390 by 844
pixels with a touch screen. `tests/document-page.spec.js`,
`tests/document-threads.spec.js`, `tests/document-highlight.spec.js`,
`tests/document-conflicts-and-edits.spec.js`, the delivery panel's test in
`tests/state-words.spec.js`, and the first five tests of
`tests/document-epics.spec.js`, set their own two sizes, as below.

## Installing what they need

They use Playwright Test, pinned at exactly 1.56.1 in that folder's own
`package.json`, with no lock file, and their packages live in that folder's
own `node_modules`, which Git ignores. Install them once in your checkout, and
again whenever `package.json` changes:

```sh
cd internal/dashboard/browser
npm install --no-package-lock --ignore-scripts
npx playwright install chromium
```

The second command installs the one Chromium build that Playwright release
was made for, outside the checkout.

## Running them

From the top of the checkout:

```sh
make dashboard-browser              # every test, in both windows
make dashboard-browser-ready        # the readiness test alone, in the desktop window
make dashboard-browser-one-process  # every test, in both windows, Chromium as one process
```

Playwright's setup (`setup.js`) builds the sample data server,
`internal/dashboard/fixtureserver`, with the `go` the Makefile uses, starts it
with `-json` and `-scenario` for the samples the tests open, and stops it when
the tests end; the server also stops when the setup's process closes its
standard input, so a killed run does not leave it serving. Each test puts the
sample's token in the page's local storage first, as if a person had entered it
once. Nothing they write lands in the checkout: the built server, Playwright's
results and any screenshot of a failure go to
`$YOYODYNE_TEST_SCRATCH/dashboard-browser` where the harness sets that folder,
and to a new temporary folder anywhere else.

## The samples they open

The saved samples are short, and a list that never shortens looks fine with
three rows, so the server also offers a `long` sample, built when it starts
rather than saved (`internal/dashboard/fixtureserver/long.go`). It repeats the
busy sample's entries with new identifiers until every list the main page
draws as rows holds at least 50 entries, and the merge queue 60 with a third
handed back; some repeats carry a 240-character title or an unbroken path of
more than 80 characters, and each repeat's times move back, so the sample spans
several days. It is in epic mode with the three open epics of
`testdata/fixtures/epics-cards.json`, so it shows the Open epics section too.
The readiness test runs on it and on the `quiet` sample. Its Go tests hold every
list to its length, and every list of the standing the page's script reads to
being lengthened or named in `longExempt` with the reason it is never long, so
a new list cannot stay short unnoticed. To look at it in your own browser, run
`go run ./internal/dashboard/fixtureserver -scenario long`.

Two more samples are the quiet page with other epics: `epics`, in epic mode with
the open epics of `epics-cards.json`, and `goal`, in goal mode.

One file, `tests/onedashboard.spec.js`, opens the one dashboard's page
(`internal/machinedash/assets`) rather than a factory's. Its tests of the
token need no sample: each serves the page's files from the checkout and
answers its readings itself, so it can refuse a token or change the token it
accepts as a restart would. They check what the page says when it asks for a
token on a first visit, after a token typed in is refused, and after a kept
token stops working because the one dashboard restarted. Its last test opens the
`one-dashboard` sample, which is the `work-items` sample behind a real one
dashboard as its factory `yoyodyne`
(`internal/dashboard/fixtureserver/onedashboard.go`), and follows the front
page's link to every work item there.

## What each test file checks

Besides the readiness test, these checks run. The first five run in both
windows, with one test for each list or section so a failure names
what it found:

- `tests/order.spec.js`: on the busy and long samples, the main page's sections
  appear in the order `sections.json` lists, by each heading's name without any
  count, and the long sample shows every section listed. The file records the
  design's order; a change that reorders the page changes it.
- `tests/folding.spec.js`: on the long sample, every list `lists.js` names has
  one button in its heading carrying `aria-expanded`, which folds and unfolds
  its rows and opens no pop-up; and the Blocked list keeps its rows each time
  the page draws a new reading. The rows are counted until they are the number
  looked for, because Playwright finds them and counts them in two steps and a
  reading drawn between the two takes the rows it found off the page.
- `tests/idle-slots.spec.js`: on the quiet sample, given twelve idle developer
  slots, that they are listed on request, that the heading, the rows and "Show
  all" give one number, and that what the ready items wait for is outside the
  list and in view while it is shortened, whole or folded.
- `tests/rows.spec.js`: on the long sample, no list shows more than 10 rows on
  load, and a longer one has a "Show all N" button that shows the rest.
- `tests/fit.spec.js`: on the long sample, the page does not scroll sideways
  and nothing in its header or in any section reaches past the window's right
  edge.
- `tests/documents.spec.js`: on the `documents` sample, whose reading is
  `internal/dashboard/testdata/fixtures/documents-tree.json` and whose one
  document's text is under `testdata/fixtures/documents`, the Design Documents
  page's tree: the summary of how much needs work; that branches open and
  close with their caret and start closed below level 1; that each line shows
  its labels, whether it is held, then size against its limit; the filter and
  the switch for only what can be worked now; that each name links to
  `/documents/<id>` in a tab of its own, and nothing on the page cancels a
  click made with Cmd, Ctrl or the middle button; that the page there shows
  the document's header and text and the commit; that an id naming no document
  gets the answer for a path the dashboard does not serve; and the switch
  between the formatted text and the text as written. That last test asks the
  page whether the build carries the Markdown library. Where it does, the page
  must open Formatted, with headings, lists, a table, code and links drawn;
  show HTML in the text as text and never run it; take each kind of link to
  the right place; and switch to Raw, keep `?view=raw` across a reload, and switch
  back. Where it does not, the page must show Raw and say the formatted view is
  not available. These run in both windows, except the test that clicks a name
  with Ctrl or Cmd held and follows the new tab: it runs only in the desktop
  window of `make dashboard-browser`. The one-process run counts it as skipped,
  because Chromium as one process closes when a second page opens.
- `tests/document-labels.spec.js`: on the `documents-labels` sample, built by
  `internal/dashboard/fixtureserver/labels.go` with a document in every state a
  label can have, that each document has the right labels in the right colours
  under its title with everything folded, read out in order and inside the
  window at 1366 and at 390 pixels wide; that the Design Documents page has the
  same ones; the short word in the tree and the phrase behind it; and what the
  folded lines say of a planned document, a disagreement, being behind the code,
  and a mark that cannot be read. It also holds the words for a document behind
  the code to one wording, and a new version's label to each of its steps.
- `tests/document-filter.spec.js`: on the same sample, in both windows, the
  filter in the tree beside a document and on the Design Documents list: each
  choice and two together, search with it, nothing matching, clearing, a reload,
  a link, and the keyboard. The sample has one document whose header cannot be
  read, so the line says for every choice, and where nothing matches, that one
  could not be told and why; its name opens from the line by the keyboard, as a
  link that keeps the filter. Where every header is read, nothing is said of it.
- `tests/document-words.spec.js`: on the partly built document Reminders of the
  same sample, at 1366 and at 390 pixels wide: the word beside each agreed
  passage and its edge, with the counts seen while the lines are folded; a
  passage with a thread and a word, and what the word rests on from the keyboard
  and under the pointer; and the warning that how much is built may be out of
  date, which goes without a reload.
- `tests/document-epics.spec.js`: on the `documents-epics` sample, which is
  `documents-labels` in epic mode with the epics its documents belong to
  (`nameEpicSample` in `internal/dashboard/fixtureserver/labels.go`), the lines
  under a document's labels. Five tests set the window to 1366 by 850 and to 390
  by 844 pixels themselves, and run at both in each project:
  - a document of an epic being worked on, of one not started, of one delivered,
    and of two says each epic's state and count as its card on the main page
    does, with nothing off the side;
  - an epic nobody has named, with a finished design and a retired piece beside
    seven pieces not started, says Not started, in grey, and 0 of 7, and comes
    after a named one;
  - its link, pressed from the keyboard, opens its work item's card, and coming
    back returns to the same place with the focus on the link;
  - past two epics, a button that the keyboard can press shows them all;
  - the link, pressed from the keyboard, opens the epic's card, and coming back
    returns to the same place with the focus on the link.

  The rest run in both windows: a document whose work is under a general heading,
  or that an item only mentions, says nothing of epics; Being built now is blue, goes and comes back as
  the page reads again by itself, leaves how much is built and the focus as they
  were, and is not shown where only another piece of the epic is under way; and
  the line says so where the tracker could not be read or the reading failed, and
  keeps the epics beside that where they are from an older listing.
- `tests/epics.spec.js`: on the `epics` sample, in both windows, the Open
  epics cards: an epic with work running shows its bar, its counts and the
  members running now by title; a finished epic is a short card whose history
  is folded under one control, each list in it showing 10 rows before its Show
  all; an epic waiting on the operator says so in words and lists his waits
  first; the section comes straight after Waiting on you, one card for each
  open epic in the read model's order, and the header names no epic. The `goal`
  sample shows no cards. The last test checks the layout: cards side by side,
  at most three to a row, each about 45 to 75 characters wide, in the desktop
  window, and one column in the phone window.
- `tests/empty-sections.spec.js`: in both windows, on the `quiet`, `busy` and
  `goal` samples, the line at the foot of the main page naming its empty
  sections, sections leaving and returning without a reload, and what a screen
  reader and the keyboard meet.
- `tests/lost-answers.spec.js`: in both windows, on the `documents-waiting`
  sample, what the decisions window says when an act is answered with
  `not_known`, with something that is not JSON, or not at all: that it is not
  known whether the decision or question was taken, never that nothing was
  done, with what was written kept and the list read again. The three answers
  are in `lost-answers.js`, which `tests/document-page.spec.js` holds a message
  about a passage and the list of what waits on you to as well.
- `tests/questions.spec.js`: in both windows, a role's question answered in the
  decisions window by a choice, in his own words, and by a number typed alone,
  with the role's conversation read for the answer; one answered elsewhere, a
  failed send, a reload, a double press, a new reading, and a question reworded
  while it is open; the shared token and a person without the grant; the
  keyboard alone. Each of these starts the `questions` sample for itself, whose
  questions wait in a real conversation in a temporary folder
  (`internal/dashboard/fixtureserver/questions_test.go`). That sample is part of
  the server package's test binary, which the setup builds beside the server. On the `documents-waiting`
  sample it checks the line left by the last document approved and the last
  proposed change declined, and the words kept for each.
- `tests/front-page-items.spec.js`: in both windows, the work items in their place
  on the main page: the sections they replaced are gone and the old address and
  links lead to them; the line above them with no developer working, the slots
  taken, and why nothing is chosen; that what needs the operator is in Waiting on
  you whatever the filter hides; a run's facts on its item's card, and an open
  card whose cost changes; Roles at work; the Problems link; a new reading with a
  menu open, a search typed and the page scrolled; the words for a filter not at
  its first setting, after a reload, and for no rows; and a reason whose words
  change between two readings.
- `tests/work-items.spec.js`: in both windows, the work items' rows,
  filter, search and three orders, and that a reading that moves rows leaves the
  row at the top of the window and the focus where they were; and that an item
  that needs a decision says who decides and the question on its row, and what
  happened, the choices and since when on its card; that a run's row says when it
  entered its phase, in local time, or that this is not recorded; that What the
  states mean has every step, detail and move in words, and its picture at its
  own size in light and dark colours; and the
  documents being published below the rows, with a link, without one, with none
  to list, with some that could not be read, and with more than ten.
- `tests/page-style.spec.js`: in both windows, that Waiting on a decision has
  its content under its heading, in the colour other sections use, and the
  line saying a page is reading keeps its look; that, in the light and the
  dark colours, the words of the work items can be read and say each state, every link on a document's page is the dashboard's blue and
  underlined, and every box to write in there has the dashboard's style and
  ordinary text; and that the Design Documents, backlog and delivery pages say
  when they were read in the reader's zone, named, with no seconds.
- `tests/state-words.spec.js`: state words, the left edges of cards, type sizes
  and small labels, as [the styles document](../parts/dashboard-styles.md) sets
  them. It runs in both windows, and every test but the last two listed here
  runs in the light and the dark colours:
  - on the main page, the epic cards, a work item's card, the work items,
    the Design Documents page and a document's page, every state word has the
    one shape and one of the five colours; each card's edge has the colour of
    its state word, double only where the card waits on the operator and dotted
    only where it waits on anything else; no text is under 13 pixels; and no
    label is in capitals or spaced letters;
  - a blocked program manager, on its row and in its report, is coloured and
    edged by whether it waits on the operator, on somebody else, or on both;
  - in the panel on what became of a passage's edits, each state has the colour
    of what it says;
  - in the delivery panel, "Based on an older revision" keeps one whole box
    round all its lines, with no word outside it. This test sets the window to
    1366 by 850 and to 390 by 844 pixels itself, and runs at both in each
    project;
  - the main page shows all three edges, and "Who acts next" fits on one line.
- `tests/buttons.spec.js`: buttons and everything else to tap, on every page and
  panel and in both windows. `places` in the file lists them, so a new panel is
  added there:
  - a panel has at most one solid button, and a button given no style is quiet;
  - under the pointer, pressed and with the keyboard on it, each kind of button
    looks different and its words can be read, in the light and the dark colours;
  - at 390 pixels wide, nothing to tap is under 24 pixels tall, and words are the
    size they are at 700;
  - a chosen summary period looks as a chosen view of a document does;
  - the outline of the box to suggest an edit in does not touch its label;
  - in the impact and delivery panels a work item's name is underlined text;
  - while an act is being sent its buttons are off and say so, a double click
    sends one request, and a refusal or a lost answer brings them back with the
    reason, what was written and the focus kept;
  - in the main page's decisions window, an act still being sent on one decision
    leaves another's buttons working, and is still shown on its own.
- `tests/workflow.spec.js`: the Workflow page, in both windows. Each test starts
  a sample server of its own with `-workflow` naming a configuration file of its
  own, changes that file and reads the page again. They hold that:
  - a merge queue, a program manager, each agent's model and another project's
    agents are shown as that file has them, and nothing else is;
  - what cannot be read is said in its own box, with the rest whole;
  - a box opens to what it says, another replaces it, and Escape or Close goes
    back to the box, by mouse or touch and by the keyboard, with the panel beside
    the wide picture and under the box in one column;
  - only the program manager permitted to read runs says it may;
  - the page opens on the delivery path with every box, keeps the path chosen
    over a reload, and offers no path the configuration has nothing on;
  - Next, Back and Reset follow a path, by mouse or touch and by the keyboard;
  - checking roles draws exactly their arrows on the path, in the picture and the
    list, and with all handoffs the ones the outline lists; the roles and the path
    are kept apart and over a reload; a role with no arrow on the path, and one
    taken out of the configuration, are said; and following keeps to what is drawn;
  - Tab reaches every box and arrow in the order it is drawn;
  - the steps of a run stand below the roles under a heading that can be linked to,
    follow the configuration, and are reached in order by the keyboard;
  - the picture can be read in the light and the dark colours, the chosen arrow is
    told apart by more than colour, and nothing goes off the side at 390 pixels.
- `tests/document-page.spec.js`: the page for one document, as [the next
  section](#the-document-pages-tests) says.
- `tests/document-threads.spec.js`: the conversations beside a document's
  passages, at the same two sizes, on the sample's design made as long as the
  overview, with the conversation answered by the test: that the sidebar holds
  the thread of the passage clicked and no other, and none after a reload; where
  the marker stands, and that it can be read in both colour schemes; words not
  sent, and a message cut off as it was sent, over a reload; what came of a
  message, said in its own passage's thread alone; a late answer; the
  quoted words that bring the passage into view; the count and links near the
  top; and the hidden sidebar, by click and by keyboard.
- `tests/document-highlight.spec.js`: words highlighted in a document's text, at
  the same two sizes and on the same long design: that a drag, a double click and
  a triple click each open the actions menu once, when finished; that it covers
  none of the words and moves no text; copying, closing and opening it again; a
  second highlight; what Ask about this and Suggest an edit do with the words, and
  that the mark of an edit not submitted is never among them; a
  heading and a code block; that highlighting changes neither the passage chosen
  nor the thread; the button that a keyboard or a touch highlight gets; and a new
  reading of the page.
- `tests/again.spec.js`: which tests are run a second time, and what a browser
  slow to close does to the check, as [the section on
  that](#a-test-that-ran-out-of-time-or-lost-its-page) says. It opens no
  dashboard page: it runs the tests in `again/`, written only to end in each of
  those ways, with this folder's own configuration, and reads what that run
  printed. It runs in the desktop project alone.
- `tests/document-conflicts-and-edits.spec.js`: at the same two sizes, on
  `sample-goals` made as long as the overview: that Conflicts lists the agreed
  passages the product breaks first and the ones not checked last, folded with
  their count, and that an entry opens its passage; the evidence an edit recorded
  as already true names, one since taken out, and one in words; what Changes says
  under each passage of the edit's outcome, the work it names and what landed, for
  every outcome, a passage not agreed or gone, and each record that could not be
  read, with one request for all, every button reached by Tab, and the way to the
  delivery panel and back; an edit refused,
  lost and taken after another passage was clicked, with what is said and where;
  a lost one submitted again, whose thread is read first;
  the mark of an edit not submitted, over a reload, by keyboard and in both
  colour schemes; what the editor says of changes already waiting to the passage,
  opened whole, with none waiting and with some or all unread, the edit taken each
  time, and a list of twelve folded by its heading and showing ten; and one title shown, whatever the text opens with, with a link to the
  heading left out going to the top.

`lists.js` says how each test finds a list (its part of the page, its heading
and its rows) and how many entries the long sample gives it, so a change that
moves a list or its heading changes it there.

### The document page's tests

`tests/document-page.spec.js` opens, on the `documents` sample, the page for one
document read as the product's specification, against section 7 and the rule of
section 8 that no area drawn from real records is headed as an example, in
[the owner document page design](../designs/document-tree-as-the-specification.md).

Every test but one runs twice, at 1366 by 850 and at 390 by 844 pixels, the
sizes the design names, both in the desktop project, so the phone project skips
them. The other runs once, in the desktop project at its own window size,
because the size does not matter to it. The tests open the sample's design and
`sample-goals`, a goals document kept under `testdata/fixtures/documents` for
its agreed Goals section, and the one run once opens all five documents kept
there.

Reading the document:

- the text's size, line height, measure and contrast and its three heading
  sizes; the Agreed mark; the lines about the document set apart from its text;
- the title shown once above the text and on the browser's tab, and the text
  beginning no more than 320 pixels down at 1440 by 900; the one line about the
  document, what it says folded, and that it opens and is remembered; each
  unsettled thing with the way to its place;
- that only the selected passage shows its small button and no passage is named
  by its address, with Tab and Enter selecting;
- the menu of actions, by a right click and by that button, and where the
  browser's own is kept;
- the stage and the check against the code in words; search; a copied link and
  the return to the passage last read;
- in the test run once, that each of those five documents shows the passages
  `/api/documents/<id>` names, by address, order and Agreed mark, including
  those around the code block, table and nested list in `documents-pass`.

The sidebars:

- the tree, each name indented under its parent, in title order and wrapped
  under itself, and its hide button, which is remembered; the folding tree with
  the read model's counts, in short with the whole sentence by pointer and by
  keyboard, as on the Design Documents page, and each problem as one line that
  opens to the whole of it, with who fixes it;
- each sidebar's width, in three tests: by drag and by keyboard, and that it is
  remembered; its limits; and that none applies on a phone;
- that no sidebar's button lies over words;
- the button that hides the conversation, and an answer said on it.

The conversation, the graph and editing:

- the thread, the graph with its list form, and editing in place, each opened
  and closed by keyboard;
- asking about highlighted words, by the button Tab reaches and by a right click;
  a highlight over several passages sent whole about the passage it starts in;
- passages marked Thread and opened by a click; that a click never drops or
  misdirects unsent words, and that they come back with their own passage;
- an answer in three parts, each shown as it arrives, with the indicator on from
  sending until the answer ends;
- each sent message's step, also after a reload, and a failed one's words put
  back;
- that a question for the owner opens the impact panel, its buttons in view;
- that the thread sets your messages and hers apart by side, rule and colour,
  also with forced colours.

The panels:

- Changes and Conflicts, opened and closed by keyboard, Changes also while its
  history is still being read and Conflicts also where none is recorded; each
  entry with a passage opening it in place, selected and in view; what was
  marked as seen kept over a reload; and, where a document's header cannot be
  read, that which passages are broken or not checked is said to be not known;
- the impact, outcome, delivery and verification panels, each opened and closed
  by keyboard beside the passage it quotes, every outcome, state and reason for
  not checked in its own words, and nothing called verified without a passed
  result;
- that the delivery panel says so where only the document still records a link
  the work item has ended;
- that no area is headed as an example;
- that the side panels' plain notes are not in the problem colour.

Readings that are slow, fail or repeat:

- that a first reading under way is said as loading and becomes the document
  without a reload, while a failed one is said as an error;
- that replies, passage marks and the count of what waits on you update without
  a reload, and a changed text is offered in words without moving what is read
  or covering the message box, on Playwright's clock;
- that those readings leave an opened work item, a half-written reason and the
  focus alone, keep what was last read when one fails, say when the token is
  refused, and stop while the tab is hidden.

## Every check passes on the page as it is

Every check must pass on the page as it is, with none marked as expected to
fail on `main`: `internal/dashboard/browsermarks_test.go`, run by
`make test`, fails, naming the file and line, on any entry in a spec's `marks`
or any direct call to Playwright's `test.fail` under
`internal/dashboard/browser/tests`. A new check that today's page fails lands
in the same change as the fix for it; where that fix is too much for the
change, leave the check out and report the problem with the check it would add,
so both are admitted as work of their own. Never skip or delete a check to make
the suite pass. Each spec may keep its empty `marks` and the helper that applies
them, so you can use a mark on your own branch while you work, as long as none is
left when you hand the change over; a mark naming no test stops the spec from
loading.

## A test that ran out of time or lost its page

On a busy computer a test can fail for a reason that says nothing about the
page. So `make dashboard-browser` and `make dashboard-browser-ready` run a test
once more, by itself after all the others, when everything it failed with was
its own overall time limit, setup and teardown included, or its page, context
or browser closing (`again.js`):

- If it passes the second time, it does not fail the check. If it ends badly
  again, for any reason, it does.
- A wrong result is never run again, nor is a check that gave up looking for
  something the page never showed, nor a test with either beside a time limit.
- At most 20 tests are run again. Where more than 20 ended this way, none is,
  and the check fails saying how many there were.

A test has 30 seconds in all, and one in `tests/document-page.spec.js`, whose
tests are the longest, has 90.

The other tests run whatever one of them does. The check's last lines name each
such test, why, and how it ended the second time:

```
run again: [phone] work-items.spec.js:236 <the test's name>, because it ended on its own time limit; it passed the second time
```

The one-process run below runs nothing again.

A browser that takes too long to close after its tests have finished does not
fail the check by itself (`close.js`). It is killed, so none is left running, and
the last lines say so:

```
slow to close: 1 browser took too long to close after the tests in it had finished, and was stopped; that alone does not fail the check
```

A test that failed still fails the check beside it, and so does every other error
that belongs to no test, such as a setup that failed, a file that did not load,
or a browser that never started.

## When they cannot run, or ran nothing

Where Node, the packages, or Chromium is missing, each target exits non-zero
with a line starting `yoyo check could not run:` naming what is missing and the
command that installs it. The harness reads that as a check that could not run,
not one that failed, so it spends no repair attempt.

A run that checked nothing fails. The tests' own reporter, `count.js`, ends
every run with a line saying how many tests ran and how they ended, then one for
each sample a test opened, and one for tests that ended before opening any, such
as one whose browser did not start:

```
dashboard browser tests: 109 tests ran: 109 passed, 0 marked as expected to fail and still failing, 0 failed, 1 skipped
  on the busy sample: 2 tests ran: 2 passed, 0 marked as expected to fail and still failing, 0 failed
  on the documents sample: 11 tests ran: 11 passed, 0 marked as expected to fail and still failing, 0 failed
  on the long sample: 95 tests ran: 95 passed, 0 marked as expected to fail and still failing, 0 failed
  on the quiet sample: 1 test ran: 1 passed, 0 marked as expected to fail and still failing, 0 failed
```

Where no test ran, or the browser did not start, or closed under a test that did
not then pass when run again, it prints a line starting `the dashboard browser
check failed:` naming the cause, and the run fails even where Playwright would have passed it, by counting a
browser that went away as the failure a marked test expects. In the one-process
run below, that says nothing against the change, so the reporter prints a line
starting `the dashboard browser run could not start Chromium as one process:`
where Chromium would not start, and fails only a run in which no test ran. Only
each test's last attempt counts, so one that passed when run again, by the check
or by Playwright's `--retries`, is counted as `passed only when tried again` and
does not fail the run. The reporter also writes how many tests ran to the file the
Makefile names in `DASHBOARD_BROWSER_COUNT`, and each target fails with the same
opening words where the tests exit zero without writing a number above zero
there, so a run whose reporter never ended cannot pass either.

All the output, Playwright's list of tests included, is kept in the run's event
log, `runs/<run>.events.jsonl` under the product's folder in the harness's state
directory. Where the tests run as a check and pass, the run record keeps their
closing lines, the counts among them, in `checks_passed.ran`; where they run as
the test of the environment that provides a browser, it keeps their last 200
lines with that test's result, passed or not
([what a run keeps of a check's output](configuration/runs.md#what-a-run-keeps-of-a-checks-output)).

`internal/composition` holds all three targets to that, over a stand-in
`node`: missing tools as a check that could not run, and tests that exit zero
having run none, or without saying how many ran, as a failure. It holds only the
one-process target to setting `DASHBOARD_BROWSER_ONE_PROCESS` to 1, and
`scripts/dashboard-browser.paths` to choosing the tests for a change to
`internal/dashboard`, to the one dashboard's page under
`internal/machinedash/assets`, to what the Workflow page's picture and words are
made from, or to the list itself, and for nothing else. The list names each of
those files, so a change to one of them alone runs the tests too.

## Running them inside a developer's sandbox

A developer may run them as one process, as its own evidence; the harness's
run decides. Inside the developer's sandbox Chromium cannot create the
socket file it makes as it starts, so it starts only with its
`--single-process` option. `make dashboard-browser-one-process` runs every test
in both windows with `DASHBOARD_BROWSER_ONE_PROCESS` set to 1, which is the only
thing that makes `playwright.config.js` add that option. A developer whose
change touches `internal/dashboard` runs it before submitting and records the
result as its own evidence.

As one process, Chromium closes when a second page opens, and Playwright opens
one for every test, so in this run alone `playwright.config.js` has each worker
keep one page for all its tests: Playwright's context reuse sends it to
`about:blank` and clears its cookies and storage between tests. A test that
fails still ends its worker, and the next test starts a new browser. So the
change is answerable for every test that fails here, and the target fails,
naming it.

At the end, `oneprocess.js` prints how many tests ran and how many failed, says
that the page was kept, and names apart any test that still ended with
`Target page, context or browser has been closed`. Such a test means keeping
one page stopped working, most likely after a Playwright upgrade, and says
nothing about the change; it spends no repair attempt.

## Which run decides a change

The run that decides a change is the harness's own, outside that sandbox, once
`.yoyodyne/config.yaml` names the checks: `make dashboard-browser` as the path
check over `scripts/dashboard-browser.paths`, and as the test of the
environment that provides a browser, with `make dashboard-browser-ready` as its
readiness check. That configuration, and the installs on this machine, are the
operator's; [the design](../designs/dashboard-design.md#browser-tests) says
what it holds.
