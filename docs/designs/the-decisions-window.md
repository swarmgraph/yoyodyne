---
id: the-decisions-window
kind: design
title: 'The decisions window: how an open decision is laid out, and what it says when the decision was settled somewhere else'
supports:
    - v1-goals
built: proposed
parent: dashboard-design
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-31T07:04:43.062793Z
    reason: 'Two pieces of work on the dashboard''s decisions window wait for a design: laying out an open decision so its answers follow its text (yoyodyne-8a8zs.18), and saying what was decided when it was settled somewhere else (yoyodyne-8a8zs.19). The Lead Product Manager restated both decisions on those items on December 30, 2026. This says how each is built, from the code on main at 4bdfd0127. It is a document of its own because the design on answering a decision on its item is still in the merge queue and cannot be revised yet. No test was run.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-31T07:04:43.062793Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 358, for document-358.1 under the automatic approval policy
---
# The decisions window

Part of: overview > dashboard > dashboard-design

## What this is for

The button in Waiting on you opens a window that puts each of the operator's decisions to them, one at a time. This design calls it the decisions window. It says two things about it:

1. in what order an open decision shows its parts, so that the answers follow the text they answer (yoyodyne-8a8zs.18);
2. what the window says when a decision was settled somewhere else while it was open (yoyodyne-8a8zs.19).

The Lead Product Manager decided what the operator sees in both, in notes on those two items on December 30, 2026. Those notes are followed here point by point. This design adds what they leave to it: where each existing field goes, which records are read, and what happens at the edges.

It serves the goal that the harness's surfaces read clearly, and the milestone measure of useful software for each hour of the owner's attention.

Which acts the page may take, and the grant each needs, stay as [the dashboard design](dashboard-design.md#acting-from-the-dashboard) sets them. How the window is used today is in [the guide on deciding from the page](../guides/deciding-from-the-dashboard-page.md). Answering on a work item's own row or card is a later piece (yoyodyne-l9py6) with a design of its own. It uses the parts built here.

## What is there today

The code was read on main at 4bdfd0127 on December 30, 2026. The window is in `internal/dashboard/assets/dashboard.js`, from `drawDecide` to `closeDecide`, and in `shell.html`.

- The heading is the kind of decision, such as "question to answer". Under it are the count and the time of the reading, then every field in one list, identifiers included, and last the buttons, with Previous and Next first among them.
- Previous on the first decision goes round to the last, and Next on the last goes round to the first.
- After Previous or Next, the keyboard's focus stays on that button.
- A decision that left the list while it was open stays drawn with its buttons off. The line says only that it was already decided or answered elsewhere, or withdrawn. The page is sent only decisions that still wait, so it cannot say more.
- Words typed are kept in the browser under the decision's own name. That stays as it is.

## 1. The layout of an open decision

The window's own title is "Your decisions", with Close beside it. Under it, from top to bottom:

| Order | Part | What it holds |
|---|---|---|
| 1 | Moving | Previous, Next, the count such as "2 of 5", and when the list was read |
| 2 | The decision's heading | the kind and what it is about, such as "Question to answer: which release the fix goes in" |
| 3 | Who asks | the role, and since when; "not recorded" where the record does not say |
| 4 | The work item | each item the decision is tied to, by title with its number after it, opening its card; left out where there is none |
| 5 | What is asked | the question, or the one line saying what is to be approved; then what the answer lets go ahead, or what approving and declining each lead to |
| 6 | The text | what the operator reads to decide, as the next table says |
| 7 | The answers | the choices, boxes and buttons, with what came of a press directly under them |
| 8 | Identifiers | one folded line, closed at first: the decision's own identifier, the conversation, the authority it is decided under, and the goals it serves |

What the text holds, by kind:

| Kind | In this order |
|---|---|
| A document | why it was written; why it is the operator's; what changes, with before and after; the whole document |
| A proposed change | the document it changes; the change; before and after; why; what the owning role recommends; why it is the operator's |
| A question | why it asks; why it is the operator's |

- **Nothing shown today is dropped.** Each field moves to one of the eight parts. A field that repeats another word for word is shown once.
- **What is missing from the record is said in the text, before the answers,** because it bears on the decision. It is never put in the folded line.
- **Which session this is** stands in one line directly above the answers, with Use a different token beside it when it is offered. Whoever may not answer sees why there.
- **Send and Approve are the one solid button.** Every other button is outlined or underlined, as [the dashboard styles](../parts/dashboard-styles.md) require.

### Reaching the answers

- At 1440 by 900, a decision with a short text shows its Send or Approve button without scrolling. The browser test's short text is a question of two sentences with three offered answers and one sentence of why. For the other two kinds it is a document or a change of three lines.
- Where that button is out of view when the decision is drawn from its top, a link called "Go to the answers" stands beside the heading. It moves the view and the keyboard's focus to the first control of the answers. Whether to show it is measured on the page and not worked out from the length of the text, so it is right at every window size. It is measured again when the window changes size.
- At 390 by 844 everything is in one column and nothing scrolls sideways. Long lines wrap. A block of code or a table inside a document scrolls within its own box.

### Moving between decisions

- With one decision there is no Previous or Next, and the count says "1 of 1".
- On the first, Previous is off. On the last, Next is off. They no longer go round. A button that is off stays where it is and can still hold the focus, by the page's own way of turning a button off.
- Moving shows the other decision from its top, with the focus on its heading, so a screen reader reads out which decision this is. Words typed in the one left are kept, with the form they were in.
- A new reading of the page may change the count and turn Previous or Next on or off. It never moves the reader to another decision, scrolls the text, moves the focus or closes the folded line.
- Opening a work item's card from a decision puts the card over the window. Escape closes whichever of the two was opened last. Today Escape always closes the decisions window first, which would be wrong here. Closing the card returns the focus to the item's title, with the decision as it was left.

### What came of a press

- A press that was refused, or that may not have been taken, is said directly under the buttons it was about.
- A document or a change decided from here leaves the list, and the next decision takes its place. What was decided is then said above the next decision's heading, naming the one it was about by its title, and the focus goes to that line. Put beside the next decision's buttons, it would read as if it were about them.
- A question answered from here stays drawn, as today, with what was sent said where its answers were.
- Where nothing else waits, the line stands beside the words saying so.

## 2. When a decision was settled somewhere else

### What the window says

The line stands under the buttons, which are off. It gives what the record holds:

| What happened | The line says |
|---|---|
| approved | that it was approved, by whom and when |
| declined | that it was declined, by whom and when, and the reason |
| answered | that it was answered, by whom and when, and the words given; where the record says it was answered on the dashboard, that too |
| withdrawn | that it was withdrawn, by which role and when, and the reason |
| replaced by a newer version | that a newer version took its place, and when; a button opens that version if it still needs a decision |
| not known | "This was settled, and what was decided is not known." It says whether there is no record or the record could not be read. |

- After any of them it says that nothing was sent from here and that the words typed can still be copied.
- **It never guesses.** A name, a time or a reason the record does not hold is left out, and the line does not suggest one.
- The line is in a place a screen reader hears when it changes. The focus does not move, and neither does the reader's place in the text.
- The count at the top changes at once to say that this one is settled and how many still wait, because a reader in the middle of a long text cannot see the line by the buttons.
- The boxes can be read and copied from, and not typed in. The words go when the reader closes the window or moves to another decision.
- **Previous and Next work from the place it held.** Next goes to the decision that followed it, and Previous to the one before it. Each is off where there is none. With one other decision left, only the one that leads to it is on.
- Where the operator presses at the same moment and is refused because the decision no longer waits, the page reads the list again and shows this line in place of the refusal, so there is one account and not two.

### Where the answer comes from

One function in `internal/readmodel` takes the kind, the agent, the conversation the decision was shown from and its identifier. It gives one of the six outcomes with what the record holds. The page only words it.

| Kind | The record | How it is matched |
|---|---|---|
| A proposed change | the amendment log's decision, which holds the verdict, the reason, who decided and when | the proposal's identifier |
| A question | the `concern.answered` line in a conversation's log | the question's identifier and the conversation it was asked in, both of which the line carries |
| A document | the `document.approved`, `document.declined`, `document.withdrawn` and `document.replaced` lines in a conversation's log | the document's number and its name, as below |

- **It is asked first whether the decision still waits on the operator.** If it does, the function says so and gives no outcome, and the page goes on as it was. This matters for a document: its approval is written in the log before the document is, so an approval that then failed leaves a line saying approved on a document that still waits.
- **A document's outcome is the latest of its four kinds of line.** An approval that failed and was followed by a decline is a decline. Any other line, such as one saying that the document was found in the repository, is not a decision and gives not known.
- **A new conversation may have settled what an older one asked.** A conversation started in place of another takes over its open questions and documents and writes their outcome in its own log. So the log of the conversation shown is read first. Where it holds no outcome, the log of the recorded conversation that names it among those it replaced is read.
- **A document's number alone is not enough in that second log.** The new conversation counts from the start again. The number must match, and so must the document's name, which the first log's `document.drafted` line holds. A line that follows a draft of the new conversation's own under the same number is about another document and is not used.
- **A replaced document is followed to its newest version,** through each `replaced_by`. The button is offered only where that version is in the list of what waits.
- **A line that cannot be read** in a log that was searched, with no outcome found, gives not known because the record could not be read. It is not the same as finding no record, and the two are said apart.
- A proposed change that is still undecided but is no longer the operator's gives not known. The log holds no decision to report.

### How the page asks

- A `GET` at `/api/decisions/settled`, with the kind, the agent, the conversation and the identifier. It changes nothing. Any token that may read the dashboard may ask it, because the same records are readable there already. It is refused for a foreign host and carries the same headers as every other reading.
- The page asks once, when it finds that the open decision has left the list, and not at every reading. Until the answer arrives the line says that the decision no longer waits and that what was decided is being read. Where asking fails, the line says not known, and the page asks again at its next reading of the list until it gets an answer or the reader leaves the decision.
- Conversation logs can be very large. They are read through `ConversationStore.EventsOfType`, naming only the kinds of line above, so that each later question reads only what was added. That keeps to [the decision on saved readings of logs](../decisions/kept-log-readings-are-bounded.md). No log is loaded whole, and the reading made every ten seconds does no more work than before.

Nothing new is recorded, so there is nothing to clear up after a restart and no older record to mend.

## Build pieces

1. **The layout** (yoyodyne-8a8zs.18). Section 1, for all three kinds, with the guide on deciding from the page. In `internal/dashboard/assets` and its browser tests. About 400 to 500 changed lines.
2. **What was decided somewhere else** (yoyodyne-8a8zs.19). Section 2, with the same guide. In `internal/readmodel`, `internal/dashboard`, its assets and its browser tests. It follows piece 1, because both change the same code. About 500 to 700 changed lines. It may pass 600 because splitting it would leave a reading that no page shows, which cannot be checked as the operator would see it.

Answering on the row and the card (yoyodyne-l9py6) follows both. It draws the same answers part, and says the same line there.

## What a reviewer can check

For piece 1, in browser tests at 1440 by 900 and at 390 by 844, for a document, a proposed change and a question, each with a short text and a long one:

- the eight parts come in the order of the table, and the identifiers are folded;
- the Send or Approve button of the short text is in view without scrolling at 1440 by 900, and there is then no link to the answers; the long text has the link, and it takes the focus to the first control of the answers;
- one decision has no Previous or Next; the first has Previous off and the last has Next off;
- after a move the heading has the focus, the window is at its top, and the words typed are there on return;
- a new reading that adds a decision before the open one changes the count and nothing else;
- an answer is reached and sent by keyboard alone;
- nothing scrolls sideways at 390 by 844;
- Escape closes a card opened from a decision and leaves the decision open.

For piece 2, in tests of the read model:

- each kind settled elsewhere gives the outcome, the person, the time and the reason or words that its record holds;
- a missing record and an unreadable one each give not known, and are told apart;
- a decision that still waits gives no outcome, including a document whose approval was logged and then failed;
- a question and a document taken over by a new conversation and settled there are found, and another document under the same number is not taken for it;
- a document replaced twice leads to the newest version.

And in browser tests at both sizes, for each kind:

- the line gives the outcome in words, the buttons are off, nothing is sent, the words typed are still there, and the focus has not moved;
- the count changes at once, and Previous and Next lead to the neighbours of the place it held;
- the button on a replaced document opens the newer one, and is not there when the newer one needs no decision;
- a failed reading says not known, and the next one that succeeds replaces it.

## What was considered and not chosen

- **Sending settled decisions with every reading of the list.** The page would need no second question, but every reading would search the logs for something that is almost never on screen, and the page would have to be told how long to keep each one.
- **Working out the outcome in the page** from what it last saw. It could only guess, and the note rules that out.
- **Buttons that stay in view at the foot of the window while the text scrolls.** They would answer a text the reader has not reached the end of, and on a phone they would take a large part of the screen. The Lead Product Manager put the answers after the text.
- **A set length above which a text counts as long.** The same text is long on a phone and short on a desk, so the page measures instead.
- **Waiting to add this to the design on answering a decision on its item.** That design is still on its way to main, and both pieces would wait for it with nothing to gain.