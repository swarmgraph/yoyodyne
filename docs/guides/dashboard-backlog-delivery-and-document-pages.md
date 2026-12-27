---
id: dashboard-backlog-delivery-and-document-pages
kind: guide
title: The dashboard's backlog, delivery and Design Documents pages
built: built
parent: running-the-dashboard
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-27T11:31:59.074985Z
    reason: 'The running-the-dashboard guide has about 230 bytes left under its size limit, and the owner document page work (epic yoyodyne-k6p43) has to add to its Design Documents page section. This child guide takes the guide''s backlog page, delivery page and Design Documents page sections word for word, with their headings raised one level, so that work has room. One correction: the markdown-it paragraph said the chart library was described below, but it is described above, on the backlog page, so it now says that. It covers no code for now; the parent''s next revision drops the moved sections, links down to this guide, and moves the page assets and document readers it covers to it.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-27T11:31:59.074985Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7328, for document-7328.1 under the automatic approval policy
---
Part of: overview > dashboard > running-the-dashboard

This guide is for an operator reading the dashboard's pages beyond its main one: the backlog page, which charts whether work arrives faster than it lands; the delivery page, which charts how often and how safely changes merge; and the Design Documents page, with the dashboard's own page for one document. Starting the dashboard, its token, and the JSON answers these pages draw from are in [running the dashboard](running-the-dashboard.md).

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
It reads only the documents' headers, their text as the target branch holds
it, the record of document checks, the target branch's history, and, while epic
mode is on, the open epics as `yoyo document due` reads them, so it makes no
provider call and spends nothing.

The page draws the document tree: the overview at the top, each document under
the parent its header names, and a last branch, "Not placed in the document
tree yet", for every document that names no parent. Each branch opens and
closes with a caret; at first the overview and the documents directly under it
are shown and everything deeper is closed, and a branch you open or close stays
so as the page reads again. A branch says how many documents sit directly under
it, how many there and below need work, and, while epic mode is on, how many of
those are held until epic mode ends.

Each line shows the document's built value first, in square brackets, then its
state written as words beside its colour: **needs update**, where the last
check found the document untrue; **needs review**, where the last check could
not tell, code it covers has changed since it was last checked, or it was never
checked; **current**; or **covers no code** for a document with no code to be
checked against. While epic mode is on, a document due that no open epic
covers, by the same test the scheduled document pass applies, also says **held
until epic mode ends**, and a line under it says how it is released: you run
`yoyo document update <name>`, or an epic covering its code is named or
extended; for a document that covers no code it says instead that its owner
releases it by writing it from their own conversation with an open epic, or a
work item in one, among what it answers. Then come the document's name, its
kind and level, its path, and its size: the bytes of text below its header
against the limit its level allows, saying so where it is over. Under those, a
document that covers code shows how many days it has been behind the code, what
the last check found, how many commits to its code landed since, a link to the
forge's comparison of those commits where the remote is on GitHub, and an Open
link. The Open link opens the document in the editor
`services.dashboard.editor` names, VS Code by default, in the harness's own
copy of the documents as the target branch holds them, kept under the state
root and replaced when the branch moves, never your checkout.

A document's name opens the dashboard's own page for that one document, at
`/documents/<id>`, in a tab of its own; a click with Cmd, Ctrl or the middle
button does the same, as your browser handles it. That page shows the document
as the target branch holds it at the commit the Design Documents page was read
at: its stage, where it stands against the code, what is unsettled in it, each
problem with its place in the tree as the tree check finds it and who fixes it,
then its text. The stage is draft, waiting for approval, approved and not
landed, in the merge queue, or merged, read from the revisions the roles'
conversations keep waiting, and any but merged says the revision is not what
the main branch says. The commit
and the header are under *Technical details*. It reads the file from Git, never
from your checkout, through `/api/documents/<id>`, and the tree from
`/api/documents`, each needing the token; a new tab already has it. An id that
names no document in the tree is answered as any path the dashboard does not
serve.

Under the document's heading, above the text in either view, a line names the
document's parent: "Part of:" and the parent's title, linked to the parent's
own page here, in the same tab, so you can climb the tree one document at a
time to the overview. The overview says instead that it is the top of the
document tree and has no parent. A document that records no parent says it is
not placed in the tree yet, and one whose recorded parent is no document in the
tree at that commit names the id it records and says there is no page to link
to, rather than showing a link that leads nowhere.

The text has two views, and a switch above it, **Formatted** and **Raw**,
changes between them. Formatted, which the page opens on, shows the Markdown
as headings, lists, tables, code and links; Raw shows the text exactly as
written. The view you choose is kept in the page's address as `?view=raw`, so
a reload or a copied link opens the same view, and an address with no view
opens Formatted. In the formatted view, HTML written in a document, a script
included, is shown as text and never run. A relative link to another document
in the tree leads to that document's page here, keeping any `#heading` it
names, and is an ordinary link, so a click with Cmd or Ctrl held, or a middle
click, opens it in a tab of its own. A link to an `http` or `https` address
opens in a new tab. A link to any other file in the repository, a link to a
Markdown file that is not a document in the tree, and a `javascript:` link are
shown as their words with no link, because the dashboard serves nothing else.
Which paths are documents in the tree comes from `/api/documents/<id>`, whose
answer lists every one by its path beside the text.

Beside the text, or folded above it on a narrow window, is the tree, each
branch saying how much is unsettled under it, with a search over the title and
text of every document in the tree, made by the dashboard at
`/api/document-search` and quoting what it found. In the formatted view each
paragraph and list entry is a passage: Tab reaches each, and a click or Enter
selects one and shows its actions, Ask about this, Suggest an edit, What it
connects to, and Copy link. A passage under a goals document's Goals, a part's
Rules that must hold or a design's Decision, among others, is marked Agreed.
Coming back returns you to
the passage last read. Two buttons above the text open Changes, what changed
since you last looked, and Conflicts, with passages not checked apart; each
entry opens its passage in place. These, the thread, the editor and the graph
are drawn from invented examples headed *Example, not from your records*, and
what you do in them stays in this browser ([the
design](../designs/document-tree-as-the-specification.md#7-the-document-page)).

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
need an update and how many a review, and, while epic mode is on, how many of
them can be worked now and how many are held until epic mode ends, each with the
bytes of text the documents in it hold, and how a held one is released. It also says how
many code files no part description covers, which are due a part description
and which `yoyo document uncovered` lists. A document found to contradict
another document in the document tree is at needs update, with each
contradiction quoted under it, both passages and the commit they were read at,
and the summary counts how many there are; the number beside the main page's
link says how many of those due contradict another document
([keeping documents true of the code](documents/keeping-documents-true.md#contradictions-between-a-document-and-the-documents-above-and-below-it)).
Above the tree, a choice shows every
document, only those needing review, only those needing an update, or those
needing either, and a switch beside it shows only what can be worked now; while
either is set, every branch holding a match is drawn open, and a branch with no
match is not drawn.

While epic mode is on, a group above the tree lists the documents kept
waiting for the epics, each with **kept waiting** written beside it, or **kept
by your answer** once you have answered to keep it, and who has to act next, as
`yoyo status` lists them (see
[which epics the factory works on](epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on)). It is read from the harness's own
record of what epic mode did not start, beside the headers and history, and
still changes nothing.

`yoyo document behind` and `yoyo document due` list the same states in a
terminal, `due` with what each last check found and the week's budget,
`yoyo document check <id>` checks one document by hand, `yoyo status`
counts them, those held until epic mode ends with where each is named, and
the code with no part description in one line, and
[keeping documents true of the code](documents/keeping-documents-true.md#what-a-document-covers) says how a
document records the code it covers and how the quick check after each landing
decides its state.
