---
id: reading-a-document-page
kind: guide
title: "Reading a document's page: one document, its passages, and the panels beside them"
covers:
    - internal/dashboard/assets/document.js
    - internal/dashboard/assets/document.html
checked_at: 831c41119a5123369f2dbcf4ea2f8445877e239d
built: built
parent: dashboard
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-27T11:45:00Z
    reason: "moved out of the guide on running the dashboard, which had a few hundred bytes left under its size limit; the paragraphs about one document's own page, from 'A document's name opens the dashboard's own page for that one document' through the paragraph on passages and the Example heading, are moved as they were, and the description of the impact, outcome, delivery and verification panels (yoyodyne-5hiji.2.2) and this opening paragraph are added."
---
# Reading a document's page: one document, its passages, and the panels beside them

Part of: overview > dashboard

This guide is for an owner reading one document on the dashboard, at `/documents/<id>`. It covers what stands above the text, the formatted and raw views and where links lead, how passages are selected and marked Agreed, what changed since you last looked and what conflicts, how you ask the Lead Product Manager about a passage or highlighted words, and submit an edit, what a passage connects to, the panels beside a selected passage (what an edit would affect, what became of its edits, its delivery, and how it is checked), what waits on you, and how the page keeps itself up to date. Starting the dashboard and its token are in [running the dashboard](running-the-dashboard.md), and the Design Documents page that links here is in [the dashboard's backlog, delivery and Design Documents pages](dashboard-backlog-delivery-and-document-pages.md#the-design-documents-page).

## The page for one document

A document's name opens the dashboard's own page for that one document, at
`/documents/<id>`, in a tab of its own. That page shows the document
as the target branch holds it at the commit the Design Documents page was read
at: its title, once, then [its labels](#the-labels-under-the-title) and epics,
then one line about it, then its text. The title is the browser tab's too. Where
the text opens with a top-level heading, the formatted view leaves it out, so one
title is shown; a link to it goes to the top.

The line always says how many things are unsettled in this document, or
"nothing", how it
stands against the code (Behind the code, needs review, current, or covers no code,
with "never checked" where it never was), and how many passages have a thread.
A planned document's line says nothing of the code, because it does not describe
it yet.
Where you have words not sent, it says that too. Press it to open the rest, and again to fold it; this browser remembers which. Open, it says the document's parent, its stage, how much of it
is built, each document it disagrees with, by title, with a link and both
passages, where it stands against the code and why, with the date a check found
it untrue and a link to the part of the document that is about, where one is recorded, what is unsettled, its threads, and each problem with
its place in the tree as the tree check finds it, with who fixes it. Under what
is unsettled is a list of each thing with a way to its place: the passage a
contradiction or an open edit is about, what the check found, or the problem in
the tree.

### The labels under the title

The labels say what is wanted and what exists. They are always seen, whether the
line under them is open or folded. How much is built always comes first:

| Label | What it means | In the tree |
|---|---|---|
| **Planned, not built yet** (grey) | nothing it describes is built | Planned |
| **Partly built** (amber) | some of it is built; the document's own text says which parts | Partly |
| **Built** (green) | what it describes is built | Built |
| **Not stated** (grey) | its header should say how much is built, and does not | Not stated |
| **How much is built could not be read** (red) | its header holds a value that is none of the three, or cannot be read; the open line says why, and nothing checks it against the code until it is corrected | Not read |

Beside it stand up to four more, each only where it is true:

- **Disagrees with another document** (amber): a check found that a passage here
  and one in another document cannot both be right, and this is the one marked to
  change. The open line names the other document and quotes both.
- **Behind the code** (red): the last check found it untrue of the code it
  covers. The open line starts with the same words, then says what the check
  found and when. A long document is checked in parts, and there the line also has
  a link: to the section it is about where the part is a single section, and
  otherwise to where the part begins, naming the sections it runs from and to,
  because the check records no more than that. A planned document never has
  this label. Where the code it covers has changed since its last revision, the
  open line says "The code it plans to change has moved since this was written."
  Where a check found the plan itself untrue, the open line starts "Found wrong
  with the plan" and gives the reason, the date and the same link, or says that no
  reason was recorded. Where the plan needs a review, it says so.
- **New version on its way** (blue): a revision of it has not landed. The label
  says the step: being written, in review, approved and not landed, or in the
  merge queue. Where the step is yours it says **New version for you to approve**
  (red) instead, and pressing it opens What waits on you, where you do that.
- **Being built now** (blue): a run that has not ended, or the merge queue, holds
  an item that builds the document or serves an agreed passage of it.

A document that needs review gets no label for it; the line under the title says
so. The brief, goals, non-goals and rules have only the last two, because they say
what is wanted.

Under the labels is a line for each epic holding such an item: its title, which
opens the epic, then its state and how many of its pieces have landed, as Open
epics shows them. One being worked on comes first, then one not started, then one
over; past two, a button shows all. With no such epic, or with epic mode off,
there is no line. What could not be read is said there.

### Showing only some documents

**Filter**, above the tree, opens a menu of boxes to tick, each with how many
documents it is: Planned, Partly built, Built, Not stated, Disagrees with another
document, and Behind the code. Tick one or more of the first four to see
documents that are any of them; the last two narrow that to documents that also
have the label. With nothing ticked, every document is shown. Escape or a click
outside closes the menu.

One line under it says what is shown, such as "Partly built: 53 of 272", and
**Clear the filter** beside it shows everything again, with the branches open or
closed as you had them. While the filter is on, every branch holding a match is
open, and the parents of a match stay, in quieter text and not counted. The
document you are reading stays too, and says "Does not match the filter" where it
does not. Where nothing matches, the line says so. A document whose header could
not be read may match or not, so it is shown and not counted: the line says how
many there are, and opens their names. Where the filter itself cannot be read, it
says so and hides nothing.

Search looks only through the documents the filter shows. Opening another
document keeps the filter. This browser remembers what you ticked, and it is in
the page's address as `?show=partly-built,behind`, so a link shows the same. The
Design Documents list has the same filter and remembers its own choice. Both read
it from `/api/document-filter`.

### The stage, and what the page reads

The stage is draft, waiting for approval, approved and not
landed, in the merge queue, or merged, read from the revisions the roles'
conversations keep waiting, and any but merged says the revision is not what
the main branch says. The lines about the document sit in a bordered box above its text, in a
smaller typeface of their own with each label in bold, so they are not taken
for the text. The commit and the header are under *Technical details*, the last
of those lines. The page reads the file from Git, never
from your checkout, through `/api/documents/<id>`, and the tree from
`/api/documents`, each needing the token; a new tab already has it. An id that
names no document in the tree is answered as any path the dashboard does not
serve.

For a few seconds after the dashboard starts, its first reading of the
documents may still be under way. The page then says it is loading, asks again
by itself every few seconds, and shows the document once that reading is done. A
reading that has failed is said as an error, with its reason, and reloading the
page asks again.

Among the lines about the document, in either view, one names the document's
parent: "Part of:" and the parent's title, linked to the parent's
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

Beside the text, or above it on a narrow window, is a sidebar with the tree.
The button above it, a small outlined window with a bar near its left edge,
hides the whole sidebar, search included, and the text takes the room; the
same button brings it back. This browser remembers which you chose, for every
document's page. Until you choose, the sidebar is shown on a wide window and
hidden on one below 900 pixels wide. Each document is indented under its
parent, and the documents under one parent are in alphabetical order of their
titles, ignoring case. The document you are reading is in bold on a tint.
Beside each name is one short word for how much of it is built, in its label's
colour, where the document has that label; rest the pointer on it, or Tab to it,
to read the label's whole words. Then come its counts. A document with others
under it says, with its branch open or closed, such as "24 under it, 5 unsettled
in all": how many are directly under it, in the words the Design Documents page
uses, and how much is unsettled at it and below it together. One with none under
it says only "5 unsettled". Rest the pointer on a count, or Tab to it, to read
the whole sentence behind it, which a screen reader is always given. The line
above the text, **Unsettled in this document**, counts that document alone and
says "nothing" where there is nothing, so it can say nothing while the tree
counts what is unsettled below. A problem with a document's place is one short
line, such as "Problem: no parent recorded"; press it to read the whole of it
and who fixes it. A document with an edit to an agreed passage that has no
outcome yet says how many in one line, which opens to which role moves each next
and how long it has been open; the lines about the document you are reading say
the same. Above the tree is a search over the title and
text of every document in the tree, made by the dashboard at
`/api/document-search` and quoting what it found.

In the formatted view each paragraph and list entry is a passage: Tab reaches
each, and a click or Enter selects one. A passage with a thread has a marker at
its right, and choosing a passage also changes the conversation beside the text,
as [Finding a thread and opening it](#finding-a-thread-and-opening-it) says.
Highlighting words selects no passage and leaves the conversation as it is, and
[opens the same menu by the words](#acting-on-words-you-highlight). A click on a
passage waits about a third of a second for a second click, so that a double
click only highlights. A click on a link in a passage only follows the link. What you can do with a passage is in one menu of
eight actions: Ask about this, Suggest an edit, What it connects to, What an
edit would affect, What became of its edits, Its delivery, How it is checked,
and Copy link. The menu's first line names the passage it acts on, by its first
words. A right click on a passage selects it and opens the menu at the
pointer. For a keyboard or a touch screen, the selected passage ends in one
small **Actions** button that opens the same menu. The arrow keys move in it,
Enter takes an action, and Escape or a press outside it closes it. The browser's
own menu still opens on a link, outside any passage, with Shift held, and for a
long press on a touch screen, which highlights words there.

A passage under a goals document's Goals, a part's Rules that must hold or a
design's Decision, among others, is marked Agreed. Which passages are agreed
is decided by the harness, not the page: `/api/documents/<id>` lists the
text's passages in reading order, each by its address (the heading above it
and its place under that heading) and whether it is agreed, and the page marks
Agreed from that list. Where the document's header records them, the answer
also carries `outcomes`, what became of each edit its latest revision made to
an agreed passage, `open_edits`, the edits with no outcome yet, and `settled`,
the outcomes recorded later. The harness writes these when the role that owns
the document [says what became of each edit](documents/writing-a-document.md),
and the page shows them for [one passage at a
time](#what-became-of-a-passages-edits). Coming back, or reloading the page,
returns you to the place you last read. No passage is highlighted and no
conversation is shown until you choose a passage; only a link that names a
passage selects it as it opens.

Once a document's owner has revised its text, each agreed passage has an
identity, such as `p12.3`, which the harness keeps in the header and which the
passage keeps when it is reworded under its own heading. A passage the owner
marked agreed, though no agreed heading covers it, is marked Agreed too. Copy
link then names the passage by its identity, as `/documents/<id>#p12.3`, and
that link opens the passage wherever it stands now; a passage with no identity
yet is named by its address, and the page says beside the link that it may
point elsewhere once the text is reworded. A link by address still opens. A
passage whose words changed in the revision shown says "Reworded in revision"
and that revision's number beside it. A link naming an identity no passage
carries any more opens the document at its top and says that passage was
removed; the page cannot yet say which revision removed it, and says so.

Three buttons above the text open [Changes since you last
looked](#changes-since-you-last-looked), [Conflicts](#conflicts) and [What
waits on you](#what-waits-on-you). All three are read from your records, as are
[asking about a passage and editing it](#asking-about-a-passage-and-editing-it),
[what a passage connects to](#what-a-passage-connects-to), [what a change to it
would affect](#what-a-change-to-a-passage-would-affect), [what became of its
edits](#what-became-of-a-passages-edits) and [its
delivery](#the-delivery-of-a-passage), and [whether it has been
checked](#whether-a-passage-has-been-checked).

## Finding a thread and opening it

A passage that has a thread in the Lead Product Manager's conversation has a
marker, a small box with a double edge. It stands in the margin to the right of
the passage, level with its first line. Where there is no room for a margin, as
on a phone, it is on a line of its own directly under the passage, at the right.
It says, a line for each:

- **Thread**, with how many messages the thread holds;
- **New answer**, where an answer has arrived that you have not seen;
- **No reply yet**, where your latest message has no answer;
- **Answer on its way**, while a message of yours is on its way or being
  answered;
- **Not sent** or **Not known if sent**, where that is what became of your
  latest message;
- **Words not sent**, where you have written words about the passage and not
  sent them. A passage with such words has a marker even with no thread.

The line about the document counts the passages with a thread. Open it, and
**Threads** says how many passages have a thread,
or that no passage has one yet, with a link to each that names its heading, its
first words and what its marker says. **Not sent** lists, in the same way, the
passages with words you have not sent. A link takes you to its passage and opens
its conversation. Where some of her conversation could not be read, a line there
says that some threads may not be marked.

What a click on a passage does, and Enter on it:

- **with the sidebar on the right shown**, the sidebar changes to that passage:
  its own thread, or, where it has none, words saying that nothing has been said
  about it yet, over an empty message box. The thread of the passage before is
  taken away, so the passage highlighted and the one in the sidebar are always
  the same;
- **with the sidebar hidden**, a passage with a marker opens the sidebar with its
  thread, and a passage with none is only selected.

Pressing the marker does what a click on its passage does; Tab reaches it from
the passage. On a window below 900 pixels wide the sidebar stands in place of the
text, so hide it to click another passage.

The top of the sidebar names the passage by the heading it is under and quotes
its words. Press the quoted words to bring the passage into view in the text.

## Asking about a passage and editing it

**Ask about this** opens the thread beside the passage, with the message box in
view and the cursor in it, in [the sidebar on the right](#the-two-sidebars),
which it shows where that was hidden. The thread is read from the Lead Product
Manager's conversation, at
`/api/passage-thread?document=<id>&passage=<address>`, with
`&identity=<identity>` for a passage that has one, with the token, newest
message last, so reopening the page shows it where it was. *What the Lead
Product Manager will receive* shows the document's title, its revision, the
passage, and your draft edit of it if you have one open. **Send** posts your
question to `/api/acts/ask` with the document, the revision, the passage's
address, its identity where it has one, and the headings above it. A message
carrying the identity stays in the passage's thread wherever the passage moves;
one sent before the passage had an identity is found by its address, and says
it may now point elsewhere. She gets it in her conversation, as from `yoyo
chat`, and it decides nothing. From the moment you press Send, a turning ring
under the thread, with words beside it, says your message is being sent, then
that it is on its way, and then that she is answering. She may answer in several parts, reading the
repository or the tracker between them; each part appears in the thread as it
arrives, in order, and the thread reads itself again every 4 seconds while she
answers, with the sidebar shown or hidden. The ring goes only when her whole
answer has ended, which is when her conversation is no longer held for your
message. A refusal, such as from the shared token, is said under the box, the
ring goes, and nothing is sent. Where the dashboard cannot be reached, or its
answer is lost or cannot be read, the page
cannot know whether it took your message: it says so, keeps your words in the
box, and reads the thread again, which shows the message if it was sent. The
words and that line then go by themselves. Until then both are still there after
a reload, and the passage's marker says **Not known if sent**. Sending the same
words again first reads the thread, so a message that did arrive is not in it
twice; where the thread cannot be read, nothing is sent and the page says so.

Once the page says your message was sent, the dashboard has written it to a
file on this machine, and it is in the passage's thread from then on: after a
refresh, in another tab, in another browser signed in as you, and after the
dashboard restarts. The file is removed once her conversation holds the
message. A dashboard that stops before then sends the message when it runs
again, and sends it once. It looks for messages still to send when it starts
and every 15 seconds. It does not send one accepted more than a day ago, nor
one it cannot tell her conversation already holds; that message stays in the
thread for seven days, as not sent or not known if sent. A message that cannot
be written to the file is refused.

Each message of yours says how far it has got, and since when:

- **On its way**: the dashboard has it, and her conversation does not yet.
- **Being answered**: it is in her conversation, and her answer is not finished.
- **Answered**: her whole answer has ended.
- **Not sent**: it never reached her conversation.
- **Not known if sent**: whether it reached her conversation could not be told.
  `yoyo chat` shows her conversation.
- **Not answered**: it reached her, and her answer did not finish.

A message sent before messages had steps says none. Under each of the last
three are the reason, where one was recorded, what to do next, and a button.
**Put these words back in the box** puts a question, with the highlighted words
it was about, back in the message box; **Put this edit back in the editor** opens
the editor with the edit and what you meant by it. Nothing is sent until you
send it. Words you have already written there are never replaced: the page says
they are there and leaves them. What you then send is a new message, and a
message that was not sent, or not known to be, leaves the thread once the new
one is accepted. A question about an open edit that failed on its way to another
role offers **Ask again from What became of its edits** instead.

While a message about a passage is on its way or being answered, the passage's
marker says **Answer on its way**, whether or not its thread is open.

You can also ask about words you highlight in the formatted text, as [Acting on
words you highlight](#acting-on-words-you-highlight) says. The highlighted words
are quoted above the message box, in place of any quoted there and not sent, and
words you had typed stay in the box. A highlight that runs over several passages
is quoted whole and sent about the passage it starts in. **Send** carries the
exact words with your question, beside the document, revision and passage, and
the thread shows them with your question and her answer beside that passage.
Asking about the whole passage afterwards sends no highlight. Up to about 8,000
letters can be sent; where there are more, the page says by the words how many
too many, and leaves them highlighted.

Words you have written and not sent stay with the passage they are about.
Clicking another passage puts them aside, with the highlighted words they are
about, and choosing their passage again brings them back into the box. They are
kept in this browser as you type, so they are still there after a reload and
after the page is closed, and the passage's marker says **Words not sent**. They
are in no other browser, and nobody is sent them until you press Send. They go
once they are sent or you clear them from the box. Where a passage with such
words is no longer in the document, a line above the text quotes them, with a
button that clears them.

You can send a message and go on to another passage before the dashboard has
answered for it. What came of the message is never said in the other passage's
conversation: the marker of its own passage changes, and where it was refused, or
it is not known whether it was sent, its words and the reason are there when you
choose that passage again.

**Suggest an edit** turns the passage into an editor where it stands; the
passages above and below stay on the page, and **Ask about this edit** opens
the thread beside it. Under the editor are the change in words, a box for what
you mean by it, [what it would affect](#what-a-change-to-a-passage-would-affect)
as far as is known, and who decides it. **Submit the edit** sends the passage
as you would have it, the change, what you mean, and [what already waits to the
passage](#when-a-change-to-the-passage-is-already-waiting) to her conversation as your
own message, through the same ask act, and opens the thread. Nothing on the
page writes the document: she writes the revision where it is hers, or proposes
it to its owner, so the usual approval decides it. Asking and submitting each
need your own token and the grant to own intent.

While an edit is being sent you can go on to another passage. What came of it is
then said beside the button that hides the conversation, naming the passage by
its heading, and **Go to the passage** takes you there; the page moves nothing by
itself. Where it was refused, opening the edit again shows your words and the
reason. Where the answer was lost, the page says it is not known whether the edit
was sent. It never sends it again by itself, and it reads the passage's thread
first when you press **Submit the edit** again, so an edit that arrived is not
sent twice.

Your draft is kept in this browser as you type, with the revision it was
written against. A passage with a draft you have not submitted has a mark beside
it, under its conversation's marker: **Your edit: not submitted**, **sending…** or
**not known if sent**. Press it to open the draft. The mark is still there after a
reload, and goes once the edit is submitted or you cancel it. When the document has moved on, a line above the text says
so, and opening the draft offers **Compare it with the new text**, **Reconcile
it with the new text**, which makes it an edit of the text as it reads now, and
**Cancel the draft**.

### When a change to the passage is already waiting

You may have asked for the same edit in `yoyo chat`, or somebody may have
proposed one. **Changes to it already waiting**, under the editor, names each
revision a role has written and each proposed change that alters this passage and
that the main branch does not hold yet: who wrote it, when, and the words it
would put there, or that it takes the passage out. **Open the whole change** shows
its reason and all of its text in place. Where nothing waits, it says so. The
heading carries the count, saying "at least" where some could not be read, and
folds the list away or opens it again; a list longer than ten shows ten, and a
button that shows them all.

- **You can always submit.** Your edit may be meant to replace the one waiting.
- **What could not be read is said.** If some waiting changes, or all of them,
  could not be read, the lines say so rather than that nothing waits.
- **Some proposed changes name no passage.** They are counted, because one may be
  to this passage.

Your message names each waiting change to the Lead Product Manager and quotes its
words, so what you see is what she is told; where nothing waits it says nothing
of it. The same edit then ends as one:

- **In a document of hers**, her new revision replaces the one waiting, unless a
  run has already started on that one; the new one then waits behind it.
- **In another role's document**, she proposes the change to its owner. A proposal
  that asks for what one of hers already asks for joins it and is not recorded
  twice. She is told which one it joined, and where yours is a different change
  she says so and both are kept.

The thread beside the passage holds what you sent from the page. An edit asked for
in `yoyo chat` stays in that conversation and is not in the thread.

## Acting on words you highlight

Highlight words in the formatted text with a mouse or a trackpad, by dragging or
by a double or triple click, and the menu of actions opens by them once you have
finished. It stands by the end of the words without covering them, moves with the
text as you scroll, and moves nothing in the text. The words stay highlighted and
the keyboard stays where it was, so you can copy them with the menu open. Tab goes
into the menu. Escape, or a click elsewhere, closes it.

While the words are highlighted and the menu is closed, a small **Actions** button
stands by them and opens it again. Words highlighted by keyboard or on a touch
screen get this button, and the menu does not open by itself; Tab from the text
reaches the button. The button and the menu go when the words are no longer
highlighted. A right click on the words opens the menu too.

The menu is that of the passage the words start in, which its first line names:

- **Ask about this** carries every highlighted word, in however many passages.
- **Suggest an edit** opens the editor on that passage with its highlighted words
  selected. An edit you had already begun there is opened as you left it.
- The others act on that passage as they do from its own button.

Choosing one makes that passage the selected one, and the conversation follows.
Words in a heading, a table or a code block are in no passage, so there the menu
offers only Ask about this, which asks beside the last passage above them. A new
reading of the page keeps the highlight and the menu. Highlighting in the message
box, the editor or the conversation opens nothing, and so does the raw view,
which has no passages.

## The two sidebars

The document tree is in a sidebar on the left of the text, and the conversation
in one on the right, which also holds the panels described below. Each has a
button that hides it whole, so the text takes the room, and the same button
brings it back. The conversation's button is at the right edge of the page, a
small outlined window with a bar near its right edge. While that sidebar is
shown, the button stands beside its heading in a row that does not scroll, so
nothing in the sidebar passes under it and it stays in reach however far you
have scrolled. While it is hidden, the button stays in view as you scroll the
text. It is the only control that hides that sidebar beside
Escape, which hides it from inside and puts the keyboard back on the passage it
is about.

Bringing the conversation back shows what it held, with a message you had not
sent still in the box; where you have selected another passage since, it shows
that passage's thread. Asking about a passage, or clicking one with a marker,
shows it too. Each time a document opens or is reloaded the conversation is
hidden, at every window size, and its button shows no thread until you choose a
passage. Changes, Conflicts and What waits on you are about no one passage, so
one of them left open is open again.

While an answer about any passage of the document is on its way and the
conversation is hidden, its button says **Answer on its way**. When an answer
arrives in a thread you are not being shown, the button says so, and so does the
passage's marker, until you show that thread. The thread you are reading stays
as it is:

- **New answer** where it is in the thread the button brings back;
- **New answer about another passage** where it is in a different passage's
  thread from the one shown or brought back, and **New answer, and one about
  another passage** for both;
- **New answer about a passage** where the button brings back a panel that is
  not a thread and the answer is not about a different passage from that
  panel's, or brings back no passage at all.

This browser keeps, for each document, the latest answer you have been shown in
each thread, so the words are still there after a reload, and an
answer that came while the page was closed is announced when you open it. The
first time you open a document in a browser, answers already there are not
announced.

The thread the sidebar holds is read every 10 seconds, or every 4 while she
answers, and the document's other threads every 30. After a reload with the
conversation hidden, every thread is read every 30 seconds until you open one.
While any answer is on its way, the document's threads are read every 10 seconds
instead of every 30.
While you keep reading a text that has since changed on the main branch, the
page can follow the other threads only of passages that have an identity. For a
passage without one, a new marker or answer shows once you take the new
text or reload. Where such a passage already says **Answer on its way**, the
page reads its thread by itself every 10 seconds, so those words go, and the
button says **New answer**, when the answer arrives.

On a window at least 900 pixels wide, drag the line between a sidebar and the
text to make the sidebar wider or narrower. By keyboard, Tab to the line and
use the left and right arrow keys, Home for the narrowest and End for the
widest. The tree can be from 12rem to 26rem wide (192 to 416 pixels at the
usual text size) and the conversation from 17rem to 36rem (272 to 576), and
each stops earlier where the text would become too narrow to read. This browser
keeps each width, for every document's page, also over hiding the sidebar; a
window too small for both widths draws the sidebars narrower and keeps the
widths you chose for a larger one. On a smaller window the widths do not apply.
Until you choose a width, the graph described next opens in a wider sidebar, up
to 32rem, than the other panels do.

## What a passage connects to

**What it connects to** opens a graph centred on the passage, with the same
links under it as a list for a keyboard or a screen reader. It is read from the
documents' records, at `/api/passage-links?at=<key>` with the token. Each link is said in one
of six words, with an arrow for which way it reads:

- **is part of**: a document's recorded parent, and a passage's own document;
- **supports**: what a document's header says it supports, and the goal a goal's
  own *Supports* line names;
- **implements**: the code a document's header says it covers;
- **is checked by**: a covered file whose name says it is a test;
- **contradicts**: two passages a check of the documents recorded as
  disagreeing;
- **constrains**: a rule, a non-goal, a decision, or an agreed passage of a part
  or a design, and what links to it or what it links to.

A link in a document's text to another document is shown too, but the text says
only that one points at the other. Unless a header also says how the two are
related, its word is worked out from what kind of document each is, and the link
is marked **suggested**. So is every *is checked by* link. The list says why each
link is there. A link to a file that is no document in the tree, an invariant
included, is not shown.

Each thing is named by its document, that document's kind, and the passage's
heading and first words. What a record says of a document as a whole is on *the
whole document*, which every passage is part of: move there to see its parent,
the code it covers and what links to it. A link to a heading leads to the first
passage under it. Press anything in the graph, or its **Move to** button in the
list, to centre on it, and **Back to the passage it started from** to return.
**Read it on its page** opens a passage or document where it stands. **Show**
keeps one kind of link; past 10 links, **Show all** draws the rest. Where some
documents' text could not be read, the panel says how many, because links to or
from them may be missing.

## What a change to a passage would affect

The lines under the editor, and the top of the panel **What an edit would
affect** opens, under [a question for you where there is
one](#what-each-change-says-it-affects), say what a change to the passage would affect. The harness works
it out from your records each time you open either, at
`/api/documents/<id>/impact?passage=<address>` with the token, and keeps it
nowhere. It lists:

- the agreed passages that depend on this one: those that name it as what they
  support, those elsewhere that link to the section this passage is in, and,
  where this passage leads to a document
  under this one in the tree, that document's agreed passages. Each is a link to
  where it stands, and says which of the three it is;
- the work already admitted that a change to this document, written and waiting
  to be published, overlaps, with why. Where no change waits, it says there is
  none to compare with admitted work yet.

Each is named in words. The list stops at 50 and says how many it left out. A
document that names this whole document, and not this passage, is counted and not
listed. What could not be read is said: a document's text, or the admitted work.
Where evidence is named for the passage, a line gives [its
state](#whether-a-passage-has-been-checked) as it reads now. Where none is, a line
says it is not known whether the running product already does what the new
wording says. Which of the changes
need your answer before work starts is judged after you submit the edit, by the
role that writes it into the document. That role answers for everything on this
list, and [the panel](#what-each-change-says-it-affects) shows what it said.

## What each change says it affects

A role that changes an agreed passage in more than wording [says what the change
affects](documents/writing-a-document.md#what-a-change-to-an-agreed-passage-affects).

**A question for you comes first.** Where a waiting change needs your answer,
the panel **What an edit would affect** opens shows it at the top, straight
under the quoted passage: the question, why it is yours, what answering
unblocks, and the buttons that answer it. Above the buttons, one line names each
thing that could not be read or is not known and could change your answer, such
as **Not read: the text of 3 documents**; press it to go to the whole note,
lower in the panel. Under the buttons is who wrote the change, when, and what it
says it affects. With several questions, all are at the top, and none is folded
away.

Under any question and the list of what a change would affect, the panel shows:

- **Changes to it still waiting, and what each asks you**: each revision a role
  has written, and each change proposed to the role that owns the document, that
  says what it affects and has not landed. Under each is what its writer said of
  every passage and work item that depends on this one, and what would follow
  once it is built. Where one of them needs your answer, it is at the top of the
  panel instead, and this heading reads *Other changes to it still waiting*.
  Work is named by its title with its number after it, and opens the item's
  card. Where the title could not be read, words say so in its place.
- **Who decides a change to it**: which changes are yours and which are a
  role's to make.
- **What earlier changes to it said**: the same for each edit in the document's
  history, at most its latest 100 commits. An edit made before roles said this is
  shown as made before impact was recorded and waits on nobody. One that changed
  wording only needed none.

Each of these lists shows ten rows, and a button that says how many there are
shows the rest: the waiting changes, the earlier edits, and under each of them
its answers and what would follow. The headings of the waiting changes and of
the earlier ones carry their count, saying "at least" where some could not be
read, and fold their list away or open it again.

A question in a revision has **Approve**, **Decline** and **Talk it through
first** beside it while it is on the list of [what waits on
you](#what-waits-on-you). Approving is your go ahead, and the revision is then
published. Declining is no, and sends it back to its role with your reason.
Talking it through sends your question to the Lead Product Manager with this
passage and decides nothing. All three need your own token. A question in a
proposed change has no buttons yet: you are asked when the role that owns the
document writes the change into it.

## The panels beside a selected passage

Between What it connects to and Copy link, a passage's menu offers
four more panels, each opened beside the text on a wide window and in place of
it below 900 pixels wide, with the passage quoted at the top, and each closed
by the sidebar's button, or by Escape, which puts you back on the passage:

- **What an edit would affect**: [what a change to it would
  affect](#what-a-change-to-a-passage-would-affect) and [what each change to it
  says it affects](#what-each-change-says-it-affects), with any question only you
  can answer, from your records. The reasons that make a question yours are in
  [section 3 of the design](../designs/document-tree-as-the-specification.md#3-ruling-two-which-impacts-need-an-explicit-answer-from-the-owner).
- **What became of its edits**: each edit made to the passage and [what became
  of it](#what-became-of-a-passages-edits), from your records.
- **Its delivery**: [the epics, open work and landed
  changes](#the-delivery-of-a-passage) that carry the passage out, from your
  records.
- **How it is checked**: [whether the passage has been
  checked](#whether-a-passage-has-been-checked), by what, and why not, from your
  records.

## What became of a passage's edits

**What became of its edits** lists each edit made to an agreed passage, newest
first, with the revision, when it was made, who wrote it and why, and the words
before and after. It is read from the document's history in Git, at
`/api/documents/<id>/outcomes?passage=<identity or address>` with the token,
each time you open it. Each edit has one outcome in words:

- **Satisfied, with evidence**: the product already did it. It names the
  evidence of the passage that shows it, by name, and **How it is checked** says
  whether anything has checked it. An older one gives its evidence in the role's
  own words, which nothing has checked.
- **Covered by existing work** or **New work**: the work item, which opens under
  the entry.
- **Superseded**: the passage or revision that replaced it.
- **Declined, with a reason**, or **Wording only**, where the meaning is
  unchanged and no work was made.
- **Open, with no outcome yet**: the role that moves it next, and how long it
  has been open. The button that asks that role for news of the edit sends a
  question to its conversation with the document, the revision and the passage.
  It decides nothing, and the panel says which command reads the answer. Where
  that role has no conversation here, the Lead Product Manager is asked instead
  and the panel says why. Asking needs the grant to own intent.

An edit made before outcomes were kept says so, and one made since with nothing
recorded says that; neither is counted as open. An edit that was open and has
an outcome now names the revision that recorded it. Only the document's latest
100 commits are read, and the panel says how many older ones were not. A passage
that is not agreed has no recorded outcomes, and the panel says so.

## Changes since you last looked

This lists the changes to the document you are reading that landed on the main
branch, newest first. It is read from the document's history in Git, at
`/api/document-changes?document=<id>` with the token, each time you open it.
Each change says when it landed, the revision, who wrote it and why, and each
passage it reworded, added or removed, with the words before and after. **Open
the passage** closes the list and selects the passage where it stands now. One no
longer in the document says so and opens nothing.

Above the changes is each edit with no outcome yet, seen or not, with who moves
it next, how long it has been open, and a button that opens its passage.

**Mark these as seen** keeps the latest change in this browser, for this document
only. The list then shows what landed after it, the earlier ones folded under it.
Opening the list marks nothing, and until you have marked a document once, every
change read is listed.

- Only the document's latest 20 landed changes are read, and the list says when
  there are older ones. A list shows at most 10 changed passages until you press
  **Show all**.
- A change to the document's header alone is left out. One that changed only a
  heading, a table, a code block or where a link leads says so, and names no
  passage.
- Changes made before the document's file was moved or renamed are not shown.
- A passage reworded by more than half its words is shown as one removed and one
  added, unless its identity says it is the same passage.
- Where the text has changed since, an entry offers **Show the new text and open
  the passage**.

Under each passage is what became of the edit, in the words of [What became of
its edits](#what-became-of-a-passages-edits), read in one request at
`/api/documents/<id>/change-outcomes` with the token:

- **An open edit** names the role that moves it next.
- **An outcome that names a work item** gives its title and number, which open
  its card, its state, and whether a change for it has landed. **Its delivery**
  opens [that panel](#the-delivery-of-a-passage) for the passage; closing it, by
  Escape or the sidebar's button, goes back to the entry.
- **An edit made before outcomes were kept**, one with none recorded and a
  passage that is not agreed say so, and what could not be read is named.

## The delivery of a passage

**Its delivery** lists the work linked to an agreed passage, read at
`/api/documents/<id>/delivery?passage=<identity or address>` with the token each
time you open it. A link has two sides, and every entry says which recorded it
and at which revision: the document, whose outcome for an edit named the work
item, the work item, whose notes [say which passage it
serves](configuration/goals.md#the-agreed-passages-an-item-serves), or both.

- **Epics**: each epic you named that holds linked work, with every passage its
  work serves. **Open it at revision** shows the passage as that revision left
  it, and says whether its words have changed since; **Open the passage as it
  stands now** goes to it. A passage in a document that could not be read says
  that, and not that the passage is gone.
- **Open work**: each unfinished item with its state, in the words and colour
  the main page's work items use.
- **Landed changes**: what landed for each item and when, from the merge queue's
  records. A change they do not name is looked for in the first lines of the
  newest 1,000 merge commits, and the panel says how many older ones were not
  read. A closed item with no landed change found is listed apart.
- **Work attributed to this goal**, for a goal: each item whose goal line names
  it. The revision it was admitted against was not recorded, and the entry says
  so.
- **Work naming a passage this document no longer has**, where there is any.

An open item last recorded against a revision older than the one that last
changed the passage's words is marked **Based on an older revision**, with both
revisions and the role that moves it next: the one that admitted it. The mark
goes when that role records that the work serves the passage as it now reads,
when it records that the work [no longer serves
it](configuration/goals.md#the-agreed-passages-an-item-serves), or when the item
closes. An item that names no passage is never marked.

An item recorded as no longer serving the passage leaves these lists, while its
work goes on. Where an outcome in the document still names it, the item stays,
as recorded by the document only, and the entry says that the work item has
since recorded that it no longer serves the passage.

At most 100 items are listed, and the panel says how many were left out. What
could not be read is named. A count that items left out, older merge commits or
an unread record could add to says *at least*, or *none found* in place of zero.
The last line gives the passage's [state](#whether-a-passage-has-been-checked),
with **See how it is checked**, which opens the panel that says why.

## Whether a passage has been checked

**How it is checked** gives an agreed passage one of four states, worked out each
time you open it, at
`/api/documents/<id>/verification?passage=<identity or address>` with the token,
and kept nowhere:

- **Verified**: at least one piece of evidence is named for it, and every piece
  passed.
- **Partly met**: some passed and some did not.
- **Not met**: none passed and at least one failed.
- **Not checked**: no evidence is named for it, or none has passed or failed.

Evidence is named in the document's header, under
[`evidence`](configuration/artifacts.md#artifact-identity-and-metadata), by the role that owns the
document, in a write of the document ([naming the evidence for an agreed
passage](documents/writing-a-document.md#naming-the-evidence-for-an-agreed-passage)).

Each piece of evidence is a check of the main branch, a judgment, or something
outside the repository. A check takes its result from its latest run on main, on
this machine or on the forge, and the panel says when it ran, on which commit and
where. Where a test inside a check is named, the whole check's result counts for
it. A piece not checked gives its reason: no result yet, a result older than the
wording, a check that could not run or was skipped, a source that could not be
read, or a read that was refused. A result counts only from the commit that
published the passage's present wording; for an older one the panel names the
revision that changed the passage since.

**A judgment** is yours or the independent reviewer's. Under it are **It holds**
and **It does not hold**: choose one, say in your own words what you found, and
press **Record the judgment**. It needs a token of your own with the
[`own-intent` grant](deciding-from-the-dashboard-page.md#which-grant-each-decision-needs),
and is refused where the passage has changed since the panel showed it. Words
not yet recorded are there when you open the panel again, until a reload. At the
command line, `yoyo document judge <document> "<the evidence's name>" --holds
--words "..."`, or `--does-not-hold`, records the same thing. The reviewer's approval of a landed change whose work item
serves the passage as it now reads also counts, and the panel names the work item
and the run.

**Something outside the repository** takes what the role it names observed:
whether it held, the role's words, and the read the harness made for the role
that it rests on.

Of several results for one piece, the newest counts. A result given before the
evidence was changed to name something else does not.

Shown under the evidence, and never counted toward the state:

- a possible conflict a check of the documents recorded with this passage;
- the document's own check against the code, for a document that describes code
  already built, which is a check of the description and is never called
  verified. A planned document has no such entry;
- evidence an edit gave in words when it was recorded as already true.

**What became of its edits** names the same evidence from the other side: for an
edit recorded as already true it lists each piece of evidence the outcome names,
says which the document no longer holds, and leads here for what it came to. Where
the evidence was given in words, it shows them as the role wrote them and says
they have not been checked.

## Conflicts

The states of the document's agreed passages are read at
`/api/documents/<id>/standings` with the token, each time you open this view.

**Agreed passages the product breaks** come first: each one with a piece of
evidence that failed. An entry gives the passage's state, each piece of evidence
with what it came to, when and at which commit, what is not known, and who moves
it next. A line above them counts the agreed passages in each state.

**Documents that disagree** lists each contradiction a check of the documents recorded between this
document and another ([how they are
found](documents/keeping-documents-true.md#contradictions-between-a-document-and-those-it-is-joined-to)).
Each shows both passages as they were quoted, why the two documents were
compared (one is above or below the other in the tree, one says in its header
that it supports the other, or one links to the other), when and at which commit
they were read, what is not known yet, and who moves it next: the owner of the
document marked to change. Between two product documents (the brief,
goals, non-goals and rules) neither is marked, and the entry says so and that the
Lead Product Manager, who owns both, moves it next. Such an entry is left out
once either document has been revised since and no longer holds the words quoted
from it. **Open the passage** selects this document's passage, and a
link leads to the other. The entry says that no test, check or review is named
only for a passage that has none. For one that has, it gives the passage's state and leads to [how
that passage is checked](#whether-a-passage-has-been-checked). An architectural invariant has no page here, so in place
of the link the entry says that it is one and where it is filed. Where a text no longer holds the words
quoted, the entry says that whether the two still disagree is not known.

**Work based on an older revision, or naming a removed passage** lists every open
item [marked so](#the-delivery-of-a-passage) for any passage of this document,
with who moves it next. A removed passage is named by what it last said and the
revision that removed it, where the document's latest 100 commits show it, and
the entry stays until that role records that the work no longer serves the
passage, or the item closes.

**Passages not checked** come last, folded, with their count in the heading. Each
gives its reasons: no evidence is named for it, or none of its evidence has a
result that counts.

**Open the passage** under any entry selects its passage and brings it into view.
Where the document's header cannot be read, the view says that which passages are
broken and which are not checked is not known.

## What waits on you

The button **What waits on you**, above the text beside Changes and
Conflicts, says how many things wait on you, `nothing`, or `could not be
read`, and opens the list beside the text on a wide window and in place of it
below 900 pixels wide. It closes by the sidebar's button, or by Escape, which puts
you back on the passage you had selected, quoted at the top of the list, or
on the button where none was. It is drawn from your records.

It lists only what waits on you and on nobody else: the same entries as the
main page's Waiting on you, read from `/api/standing`, so a decision a role
makes, a role's decision that only needs your hand to type it, and anything
waiting on a role are never on it. Each entry says what sort of thing it is,
what it is in one line of words, and **Why it is yours**, in words: a change to what
the goals admit, which only you decide, or a step only a person can take. The
identifier of a document, a proposed change, a question a role asked you or a
directive is not in that line, and neither is that of its conversation, or of a
report or run it names: they stand lower in the entry, after **Its identifier**
and the like, to read or copy. A command that holds an identifier is "the
command below" in that line, and stands whole lower down.

- **A decision**, a document waiting for your approval, a proposed change, or
  a question a role asked you, carries **Approve**, **Decline** and **Ask
  about it first**, the same acts as [deciding from the
  page](reading-the-dashboard-page.md#deciding-from-the-page) on the main
  page, and a question carries only the last. Decline asks for your reason
  first, and says where a decline is refused without one; Ask sends your
  question to the conversation of the role that raised it and decides
  nothing. Each is your own act, needs your own token, and is refused with
  the reason for the token the dashboard printed. While one is being sent, that
  entry's buttons are off and the one you pressed says **(sending…)**. What came
  of it is said at the top of the list, or beside the buttons where it was not
  taken, and a decision you decided leaves the list. An
  answer that is lost is [said as it is on the main
  page](deciding-from-the-dashboard-page.md#when-the-answer-is-lost), and what
  you wrote stays in its box. Where
  the decisions could not be read, the entry says it is decided from the main
  page instead.
- **A step only a person can take** has no button, because nothing on the
  page takes it. It says **What ends it**, then the step whole, in the words
  of whoever wrote it, with each command to type set apart so one click
  selects it, and each answer where the step asks a question. A step a role
  found also says who found it and where it is recorded.

Then each entry says where it comes from:

- a document waiting for your approval that replaces one section links to
  the first passage of that section, on that document's page here; on this
  document's own page the list closes and the passage is selected in place;
- an entry whose work item says which passages it serves links to each of them,
  in place of the item;
- anything else comes from no passage and says so: a proposed change to a
  whole document links to the document, and an entry about no document in
  the tree says that too, or that it names no work item;
- any other entry that names a work item offers **Its work item**, which opens the
  item's title, status, priority and description under the entry, read from
  `/api/items/<id>` as the main page's card on an item is.

The list is read when the page opens, each time it is opened, after each
act taken from it, and again by itself every 10 seconds, as [the next
section](#the-page-keeps-itself-up-to-date) says.

## The page keeps itself up to date

Your messages in the thread sit on the right, tinted, with a rule down their
right edge; the Lead Product Manager's sit on the left, untinted, with a rule
down their left edge. Each opens with who said it, such as "You asked", so they
stay apart where colour is turned off or forced.

Once a document is shown, the page reads again by itself, with no reload, while
its tab is in view; nothing is read while the tab is hidden. Every 10 seconds
it reads the epics and what waits on you, so they, **Being built now** and the count on
**What waits on you** are current. Only the entries that changed are drawn
again, so a work item you opened stays open, and an entry you are writing a
reason or a question in is left alone until you send it. In the same 10
seconds it reads the thread the sidebar holds, shown or hidden, or every 4
seconds while an answer is awaited. The thread is drawn again only when it
holds something new, so a place you scrolled back to in it stays put until a
message comes.

Every 30 seconds, or every 10 while an answer is on its way, it reads the document again from the target branch. Where the
text is the one shown, the page takes the new reading's marks onto the
passages where they stand, Agreed, what the thread's marker says, a passage's identity and "Reworded in
revision", and its stage and check above the text, and moves nothing. Where
the text has changed, the page takes only the thread's marker and
new answers of passages that have an identity, and of any other passage already marked
Answer on its way, leaves the text you are reading as it is, and
says so in a notice: that the document has changed on the main branch since
the page read it, the revision and commit the target branch now holds, and
that what you are reading has not moved. The notice lies over the foot of the
text, or, with a panel open on a window below 900 pixels wide, at the top of
the window, and never over the message box as the notice appears. **Show the
new text** draws the new text, closes what was open beside the old one, and
puts you back on the passage you had selected, by its identity where it has
one and otherwise by its place; a draft edit stays in this browser and is
offered against the new text, as above. **Keep reading this text** puts the
notice away until the text changes again; reloading the page shows the newest
text.

A reading that fails takes nothing off the page, and the page asks again by
itself:

- where what waits on you could not be read, the button keeps the last count
  and adds "when last read; the latest reading failed", and an open list stays
  and says why it failed;
- where the thread could not be read, its messages stay and the line above
  them says so;
- where the document could not be read, a notice says that a change to its
  text would not show yet, until a reading succeeds.

With no earlier reading to keep, the list or the thread says that it could not be
read. Where the dashboard refuses the page's token, as
after it is started again with a new one, a notice says that the page has
stopped updating itself. **Enter the new token** takes the new one and brings
you back to the passage you last read; a new token entered in another tab of
the same browser is picked up without asking.
