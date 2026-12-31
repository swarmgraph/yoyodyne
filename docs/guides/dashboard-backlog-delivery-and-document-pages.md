---
id: dashboard-backlog-delivery-and-document-pages
kind: guide
title: The dashboard's backlog, delivery and Design Documents pages
covers:
    - internal/dashboard/assets/backlog.js
    - internal/dashboard/assets/backlog-count.js
    - internal/dashboard/assets/delivery.js
    - internal/dashboard/assets/delivery-figures.js
    - internal/dashboard/assets/documents.js
    - internal/dashboard/assets/document.js
    - internal/dashboard/chartlib.go
    - internal/readmodel/designdocuments.go
    - internal/readmodel/documenttree.go
    - internal/readmodel/backlogitems.go
    - internal/readmodel/delivery.go
checked_at: 5da0ae07eb7629553b7a2305837dc57f39c9118a
built: built
parent: running-the-dashboard
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-27T23:29:45.990964Z
    reason: 'yoyodyne-kdknb: this guide took the running-the-dashboard guide''s backlog, delivery and Design Documents page sections, and its creation said the page assets and document readers it describes would move to it. This revision names those eleven files as the code it covers, all inside what its parent covers; the delivery page section is resent unchanged to carry it. The parent''s next revision takes them off its own list.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-27T23:29:45.990964Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7410, for document-7410.1 under the automatic approval policy
---
Part of: overview > dashboard > running-the-dashboard

This guide is for an operator reading the main page's list of work items, which holds every one and the state it is in, and the dashboard's pages beyond the main one: the backlog page, which charts whether work arrives faster than it lands; the delivery page, which charts how often and how safely changes merge; and the Design Documents page, which links to the dashboard's own page for one document. Starting the dashboard, its token, and the JSON answers these pages draw from are in [running the dashboard](running-the-dashboard.md).

## The work items

The link "Every work item" in the main page's header goes to the section Work
items, and so does the old address `/work-items`. It lists every item the tracker holds, each in exactly one
state, in priority order until you [choose another](#sorting-the-work-items). It
reads `/api/work-items` when the page opens and every 30 seconds after, and
changes nothing.

Each row gives the item's priority, title and identifier; its state, the detail
within it, and the step it has reached; how long it has been in that state, or
`since: not recorded` with when it was filed; and who or what moves it next, or
the item it comes after, with the reason on record. For an item a run is
carrying, the time is when the run entered its present phase, when the check it is
at started, or when what it waits on began. A run started before the harness
recorded when a phase began says `since: not recorded` until its phase next
changes. A ready item with no reason
on record says `ready, with no reason on record for not having started`. Choosing a title, or the
title of the item one comes after, opens that item's card.

A row that needs a decision says who decides, such as "The development manager
decides", and the question, in one or two sentences. Its card adds what
happened, each choice with what follows from it, and since when the decision has
been waiting. The question depends on why the run stopped. Where the harness has
no words for that, the row says what is known and that the choices are not
recorded. `yoyo status` ends its line for such an item with the same words.

Where the development manager decided to wait until a set time, the row and the
card say when that was decided and until when, and ask nothing. Once the time has
come the question is asked again.

A change the merge queue handed back asks its question only until somebody
answers it. After that its row says the decision is made and what it waits for:
the harness, another item, a set time, the epics you named, or the item being unparked. One
the development manager passed on names the role that has it.

An item can be marked in progress in the tracker without the harness ever having
run it. Nothing stopped, so it needs no decision:

- With unfinished smaller pieces, at any depth, it is held back as covered by
  them, with how many there are and the title of the first.
- Done in a role's conversation, waiting for a design, or waiting for a step only
  the operator can take, it says that, whether or not it is marked.
- Otherwise it is under Being worked on as **Marked as taken by hand**. The row
  says whose name the mark is under, since when, and what clears it. A name there
  does not show that the person is working on it.

The five bars count steps: held back, ready, being worked on, approved, merged.
A step is not a share of the work done. A stopped item keeps the step its run
had reached, and says so. An item whose step is not known, and one closed with
no merge recorded, has no bars. **What the states mean**, beside the heading, opens
a picture of the states and the moves between them. Under it is a list of every
step, every state with its details, and every move with what causes it, in a
sentence each. In a narrow window the picture scrolls sideways.

At first the list leaves out items that are held back, ready, merged, or closed with
no merge recorded, and shows an item whose record could not be read. **Filter**
shows or hides each state, each detail within it and each priority, with how many
items each has, and **Back to the first setting** undoes your choices. This
browser keeps them. The line above the rows always says how many items are
hidden and in which states, and while the filter is not at its first setting it
opens by saying so, with the same button beside the words. With no row to show,
a sentence in their place says why and what is hidden. A search is not kept. The search looks at the titles and identifiers of
every item, and offers to show a match the filter hides. A hundred rows are drawn
at a time.

An item is shown as merged only where a landing is on record, never because of
the words it was closed with. When the tracker cannot be read, the page keeps the
last list it had, marked out of date with the time it was read and the reason.

Below the items, **Documents being published** lists each document on its way to
the main branch, and each waiting for a slot or held for the development manager: its title, the step it is at, and since when, or `since: not
recorded`. While a run is publishing it, the line also has that run's time and
cost, identifier, provider, model and account. A document is not a work item, so none is a row of the view or in its
counts. A title opens that document's page; one not on the main branch yet says so
in place of a link. An architectural invariant, and the week's moves of document
headers, have no page and say so. While no document is being published, the list
is named on the line at the foot with the page's other empty sections.

`/api/work-items` answers with every unfinished item under `items`, and with the
number of items in each state, detail and priority over all of them. The documents
are under `publishing`.
`/api/work-items?finished=1` sends the merged and closed items too, which the page
asks for only when a filter or a search needs them, and at most once every five
minutes.

### Sorting the work items

**Sort by**, beside the filter, has three orders, and the line beside the section's
heading says which is in use:

- **Priority**, the first setting: the most urgent first, and the backlog's own
  order within a priority.
- **State**: the states in the order the filter lists them, each under a heading
  with its name and how many of its items pass the filter and the search, those
  not drawn yet included. Within a state the order is as under Priority.
- **Time in state**: the longest in its state first. Items that entered their
  state at the same time are in priority order. Items with no recorded time come
  last, under a heading that says so and how many there are; the day an item was
  filed is never used in its place.

Where merged or closed items belong under a heading and are still being read, or
the latest reading of them failed, the heading says that in place of a number,
and the line above the rows gives the reason. Any read before that stay in the
list. Merged and closed items are read at most every five minutes, so between
those readings a heading's number can leave out items that have just merged or
closed, and be lower than the filter's count.

The order works
together with the filter, the search and the button for the next hundred rows,
and choosing another starts again from the first hundred. This browser keeps
your choice. No order can be reversed.

When the page reads the list again while you are part way down it, the row at
the top of the window stays where it is on the screen, and the keyboard's focus
stays on its row, even where rows around them have moved. If that row is gone,
the next one takes its place. A row that has moved to the very end of the list
can only be held as far as the page scrolls. While the top of the list is in view, the page
does not move, and a new first row appears there.

## The backlog page

The link "The backlog over time" in the main page's header opens the backlog
page, at `/backlog`, which charts `/api/backlog` so you can see whether work
arrives faster than it lands. It uses the main page's token, so a tab already
signed in opens it signed in. It reads the backlog when it opens and every five
minutes after, and changes nothing.

Three controls choose what is drawn. **Show** is items filed in each window,
items closed in each window, or items open at the end of each window. **Split
by** is nothing (one total), priority, who does the work, label, ready or
waiting, or who filed it. **Time scale** is hourly (the last seven days), daily,
or weekly, with weeks starting Monday. Every window is in your local time
zone, the one your browser reports, and the page names it, for example
`America/Los_Angeles (PDT)`. A part split from an existing item is counted under the
item it came from, as one series of its own called "split from an item"; the
check box beside the controls counts parts as new filings instead.

Each item is split by what it is now, not by what it was in the window: its
priority, labels, who does it, and whether it is ready are the read model's
current values. An item with several labels is counted under each, so the
label series add up to more than the items. An item whose admission recorded no
origin is drawn under "unknown: no origin recorded". An item whose filing or
closing time the tracker did not record is left out of what that time decides,
and the page says how many there are.

Under that chart, a second one answers whether more work is closing than a
week earlier. It draws the work items closed in each day or week as a line,
with a bar over each point for the change: a day against the same weekday a
week earlier (Monday against last Monday, not against Sunday), a week against
the week before. A bar is green and above the zero line for more, red and
below it for fewer, and its height is the difference. The day or week still
under way is drawn dashed and faded, and is compared with only as much of its
comparison as had passed by the same weekday and time of day: today until now
against the same weekday last week until the same time, and this week from
Monday until now against last week from Monday until the same weekday and
time, never against the whole of last week. Its **Time scale** is daily or
weekly, in the same local time zone with weeks starting Monday, and its
**Label** keeps only the items carrying one label, from every label a closed
item carries. Hovering on a point shows the count, the count it was compared
with, and the difference, and the same figures are in its own table. Every
closed item is counted, parts split from an item included.

The page draws its charts with Chart.js 4.4.1, which the build carries in
`internal/dashboard/assets/chart.umd.js` and the dashboard serves itself, so the
page loads nothing from anywhere else. Nobody checks the library in by hand: it
is a [pinned outside file](configuration/conversations-and-reach.md#pinned-outside-files), declared by the record
`internal/dashboard/assets/chart.umd.js.yoyodyne-source.yaml`, and the harness
fetched `chart.umd.js` and its license, `chart.js-LICENSE.md`, from
`cdn.jsdelivr.net`, the host this project lists under `outside_files`; changing
the version is changing that record in a reviewed change. The page loads the
library only where it matches that record: the checksum the harness wrote
there, the version it names, and the MIT license beside it. A build whose
library is missing or does not match shows the figures as a table and says the
chart library is not in this build. The table, under "The figures as a table",
is under each chart either way. Each series is told apart by its point shape and
line pattern as well as its colour, and the chart's text and rules take the
page's light or dark colours.

## The delivery page

The link "How the work ships" in the main page's header, beside the link to the
backlog page, opens the delivery page, at `/delivery`, which charts
`/api/delivery` so you can see how often changes merge and how safely. The
backlog page links to it, and it links back to both. It uses the main page's
token, so a tab already signed in opens it signed in. It reads the measures when
it opens and every minute after, and changes nothing.

One control chooses the time scale: daily, the last thirty days, or weekly, the
last thirteen weeks from Monday. The page names the zone the periods are counted
in, for example `America/Los_Angeles (PDT)`, and says so when your browser is in
a different one, since the dashboard counts in its machine's zone rather than
the browser's.

Each measure has a panel of its own, a chart with a table of the same figures
under it, newest first: changes merged; lead time, from filing to merge, as the
median and the 90th percentile; lead time by stage, as each stage's median;
the change failure rate; recovery time; the rework rate, with the share of
merges whose item records no kind beside it; hand steps per merged change, which
is at least the recorded count; the first-pass rate; tokens per merged
change, one series per model; and check times: for each heavy check, how many
times it ran and passed, the median time of the runs that passed, the median
wait for a free place to run it, and how many runs were told to run the whole
module and why, read from every run's event log whether its change merged or
not ([how long the heavy checks took](configuration/where-checks-run.md#how-long-the-heavy-checks-took-week-by-week)).
Durations are in hours on the charts and in words in the tables, except the
check times, which are in minutes and to the second, and shares are
percentages. Each panel names the records its measure was read from.

A figure the reading does not carry is never drawn as zero. Where a measure's
records could not be read for a day or week, its table says `not recorded`,
its chart leaves a gap in the line there, and a note under the chart gives the
reason and the days or weeks it held for; a source the dashboard could not read
at all is also named at the top of the page. A day or week in which nothing
merged says `nothing merged` in the tables of the measures taken over merges,
and is a gap too, because a rate over no changes is not zero. A figure that
really is zero, such as no failed changes among two merged, is drawn as zero.

The page draws with the same chart library as the backlog page, the one copy
the build carries in `internal/dashboard/assets/chart.umd.js`, loaded only where
it matches its record, so the page loads nothing from anywhere else. A build
whose library is missing or does not match shows every measure as its table,
open, and says the chart library is not in this build. Each series is told
apart by its point shape and line pattern as well as its colour, and the charts
take the page's light or dark colours.

## The Design Documents page

The link "Design Documents" in the main page's header, with the number of
documents due beside it, opens the Design Documents page, at `/documents`,
which draws `/api/documents`: every document in the document tree, and where
each design, specification, decision, and scoped invariant whose header names
the code it covers stands against it, with every design the review of every
design against the code or a check put on the list. It uses
the main page's token, reads the documents once a minute, and changes nothing.
It reads the documents' headers, their text as the target branch holds it, the
record of document checks and of the readings of how much is built, the target
branch's history, the work items and the records of what landed for them, which
each document's [built mark](reading-a-document-page.md#how-the-mark-is-worked-out)
is worked out from, and, while epic mode is on, the open epics as
`yoyo document due` reads them. It makes no provider call and spends nothing.

The page draws the document tree: the overview at the top, each document under
the parent its header names, and a last branch, "Not placed in the document
tree yet", for every document that names no parent. Each branch opens and
closes with a caret; at first the overview and the documents directly under it
are shown and everything deeper is closed, and a branch you open or close stays
so as the page reads again. A branch says how many documents sit directly under
it, such as "2 under it", with the whole sentence shown when the pointer rests on
the count or the keyboard reaches it, how many there and below need work, and, while epic mode is on, how many of
those are held until epic mode ends.

Each line shows the document's labels first, in the words and colours its own
page has under its title: how much of it is built, then **Disagrees with another
document**, **Behind the code** and **New version on its way** where they are true ([what each label
means](reading-a-document-page.md#the-labels-under-the-title)). The line's left
edge repeats the first one's colour. Under them, in words, is where the document
stands against the code: **Behind the code**, where the last
check, or a reading of how much is built, found the document untrue, with what it found, when, and a link to the
part of the document it is about where one is recorded; **needs review**, where the last check could
not tell, code it covers has changed since it was last checked, it was never
checked, or how much of it is built [is in
question](documents/keeping-documents-true.md#how-much-of-a-document-is-built),
with why; **current**; or that it covers no code, with any question about how
much of it is built, or what a reading found untrue, on a line of its own. A planned document is never
said to be checked against the code: its line says what was found wrong with the
plan or that it needs a review, and whether the code it plans to change has moved since it was written. While epic mode is on, a document due that no open epic
covers, by the same test the scheduled document pass applies, also says **held
until epic mode ends**, unless all it waits for is a reading of how much of it
is built, which epic mode does not hold; a line under it says how it is released: you run
`yoyo document update <name>`, or an epic covering its code is named or
extended; for a document that covers no code it says instead that its owner
releases it by writing it from their own conversation with an open epic, or a
work item in one, among what it answers. Then come the document's name, its
kind and level, its path, and its size: the bytes of text below its header
against the limit its level allows, saying so where it is over. Under those, a
document that covers code and is not only planned shows how many days it has been
behind the code and how many commits to its code landed since. One that covers code also has a link to the
forge's comparison of those commits where the remote is on GitHub, and an Open
link. The Open link opens the document in the editor
`services.dashboard.editor` names, VS Code by default, in the harness's own
copy of the documents as the target branch holds them, kept under the state
root and replaced when the branch moves, never your checkout.

A document's name opens the dashboard's own page for that one document, at
`/documents/<id>`; [reading a document's page](reading-a-document-page.md)
says what it shows, how its text is formatted, and what you can do there.

The formatting is done in your browser by the Markdown library
`markdown-it`, version 14.1.0, which the dashboard serves itself, with HTML
turned off, so the page's security policy
is the one every page has and nothing is loaded from anywhere else. Like the
chart library the backlog page uses, it is a [pinned outside
file](configuration/conversations-and-reach.md#pinned-outside-files),
declared by the record
`internal/dashboard/assets/markdown-it.min.js.yoyodyne-source.yaml`, with its
license pinned beside it by
`internal/dashboard/assets/markdown-it-LICENSE.yoyodyne-source.yaml`; the
harness fetches both once those records are on the target branch. The page
loads the library only where it matches its record. A build without it, or
with one that does not match, shows Raw, with the Formatted button turned off,
and says the formatted view is not available.

The summary at the top says how many documents need work, how many of those
were found wrong and how many need a review, and, while epic mode is on, how many of
them can be worked now and how many are held until epic mode ends, each with the
bytes of text the documents in it hold, and how a held one is released. It also says how
many code files no part description covers, which are due a part description
and which `yoyo document uncovered` lists. A document found to contradict
another document is counted among those found wrong, with each
contradiction quoted under it, both passages and the commit they were read at,
and the summary counts how many there are; the number beside the main page's
link says how many of those due contradict another document
([keeping documents true of the code](documents/keeping-documents-true.md#contradictions-between-a-document-and-those-it-is-joined-to)).
A contradiction between two product documents is quoted under both, says that
neither is marked and that the Lead Product Manager moves it next, and is in
neither count.
Above the tree, a choice shows every
document, only those needing review, only those found wrong, or both of
those, and a switch beside it shows only what can be worked now. Under them is the
same filter the tree beside a document has, by how much is built, by disagreement
and by being behind the code
([showing only some documents](reading-a-document-page.md#showing-only-some-documents)).
A document has to pass all of them; while any is set, every branch holding a match is drawn open, and a branch with no
match is not drawn.

While epic mode is on, a group above the tree lists the documents kept
waiting for the epics, each with **kept waiting** written beside it, or **kept
by your answer** once you have answered to keep it, and who has to act next, as
`yoyo status` lists them (see
[which epics the factory works on](epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on)). It is read from the harness's own
record of what epic mode did not start, beside what the page reads above, and
still changes nothing.

`yoyo document behind` and `yoyo document due` list the same states in a
terminal, `due` with what each last check found and the week's budget,
`yoyo document check <id>` checks one document by hand, `yoyo status`
counts them, those held until epic mode ends with where each is named, and
the code with no part description in one line, and
[keeping documents true of the code](documents/keeping-documents-true.md#what-a-document-covers) says how a
document records the code it covers and how the quick check after each landing
decides its state.
