---
id: asking-about-and-editing-a-passage
kind: guide
title: Asking about a passage and editing it on a document's page
covers:
    - internal/dashboard/assets/document.js
checked_at: d9142b5f047c033ec0e5cd6a38b8f1967c9e5691
built: built
parent: reading-a-document-page
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-31T06:24:43.673086Z
    reason: The guide on reading a document's page is 38 bytes under its size limit (report-5d4ca9e946a940624a73c0b69ce16c66). Its section on asking about a passage and editing it is moved here, with its meaning unchanged and headings added; the old guide's section is then cut to a summary that links here.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-31T06:24:43.673086Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 341, for document-341.1 under the automatic approval policy
---
# Asking about a passage and editing it on a document's page

Part of: overview > dashboard > reading-a-document-page

This guide is for an owner who has a document open on the dashboard, at `/documents/<id>`, and wants to ask the Lead Product Manager about a passage or change its words. It answers how a question is sent and answered, how you can tell how far a message has got, what happens to words you have not sent, how an edit is written, submitted and kept as a draft, and what the page says when a change to the passage is already waiting. What else the page shows, and how a passage is selected, is in [reading a document's page](reading-a-document-page.md).

## Asking about a passage

**Ask about this** opens the thread beside the passage, with the message box in
view and the cursor in it, in [the sidebar on the
right](reading-a-document-page.md#the-two-sidebars), which it shows where that was
hidden. The thread is read from the Lead Product Manager's conversation, at
`/api/passage-thread?document=<id>&passage=<address>`, with
`&identity=<identity>` for a passage that has one, with the token, newest
message last, so reopening the page shows it where it was. *What the Lead
Product Manager will receive* shows the document's title, its revision, the
passage, and your draft edit of it if you have one open.

**Send** posts your question to `/api/acts/ask` with the document, the revision,
the passage's address, its identity where it has one, and the headings above it.
A message carrying the identity stays in the passage's thread wherever the
passage moves; one sent before the passage had an identity is found by its
address, and says it may now point elsewhere. She gets it in her conversation, as
from `yoyo chat`, and it decides nothing. Asking needs your own token and the
grant to own intent.

From the moment you press Send, a turning ring under the thread, with words
beside it, says your message is being sent, then that it is on its way, and then
that she is answering. She may answer in several parts, reading the repository or
the tracker between them; each part appears in the thread as it arrives, in
order, and the thread reads itself again every 4 seconds while she answers, with
the sidebar shown or hidden. The ring goes only when her whole answer has ended,
which is when her conversation is no longer held for your message. A refusal,
such as from the shared token, is said under the box, the ring goes, and nothing
is sent.

Where the dashboard cannot be reached, or its answer is lost or cannot be read,
the page cannot know whether it took your message: it says so, keeps your words
in the box, and reads the thread again, which shows the message if it was sent.
The words and that line then go by themselves. Until then both are still there
after a reload, and the passage's marker says **Not known if sent**. Sending the
same words again first reads the thread, so a message that did arrive is not in
it twice; where the thread cannot be read, nothing is sent and the page says so.

### How far a message has got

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

### Asking about words you highlight

You can also ask about words you highlight in the formatted text, as [Acting on
words you highlight](reading-a-document-page.md#acting-on-words-you-highlight)
says. The highlighted words are quoted above the message box, in place of any
quoted there and not sent, and words you had typed stay in the box. A highlight
that runs over several passages is quoted whole and sent about the passage it
starts in. **Send** carries the exact words with your question, beside the
document, revision and passage, and the thread shows them with your question and
her answer beside that passage. Asking about the whole passage afterwards sends
no highlight. Up to about 8,000 letters can be sent; where there are more, the
page says by the words how many too many, and leaves them highlighted.

### Words you have not sent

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

## Suggesting an edit

**Suggest an edit** turns the passage into an editor where it stands; the
passages above and below stay on the page, and **Ask about this edit** opens
the thread beside it. Under the editor are the change in words, a box for what
you mean by it, [what it would
affect](reading-a-document-page.md#what-a-change-to-a-passage-would-affect) as far
as is known, and who decides it. **Submit the edit** sends the passage as you
would have it, the change, what you mean, and [what already waits to the
passage](#when-a-change-to-the-passage-is-already-waiting) to her conversation as
your own message, through the same ask act, and opens the thread. Nothing on the
page writes the document: she writes the revision where it is hers, or proposes
it to its owner, so the usual approval decides it. Submitting, like asking, needs
your own token and the grant to own intent.

While an edit is being sent you can go on to another passage. What came of it is
then said beside the button that hides the conversation, naming the passage by
its heading, and **Go to the passage** takes you there; the page moves nothing by
itself. Where it was refused, opening the edit again shows your words and the
reason. Where the answer was lost, the page says it is not known whether the edit
was sent. It never sends it again by itself, and it reads the passage's thread
first when you press **Submit the edit** again, so an edit that arrived is not
sent twice.

### A draft you have not submitted

Your draft is kept in this browser as you type, with the revision it was
written against. A passage with a draft you have not submitted has a mark beside
it, under its conversation's marker: **Your edit: not submitted**, **sending…** or
**not known if sent**. Press it to open the draft. The mark is still there after a
reload, and goes once the edit is submitted or you cancel it. When the document
has moved on, a line above the text says so, and opening the draft offers
**Compare it with the new text**, **Reconcile it with the new text**, which makes
it an edit of the text as it reads now, and **Cancel the draft**.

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
