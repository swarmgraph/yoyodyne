---
id: messages-sent-from-a-document-page
kind: design
title: A message sent from a document's page is kept until the conversation holds it, sent at most once, and shown at every step
supports:
    - v1-goals
built: built
parent: document-tree-as-the-specification
passages:
    - id: p0.1
      at: the-ruling/1
      words: The dashboard may keep each accepted message in
      changed: 0
    - id: p0.2
      at: the-ruling/2
      words: The file is written, and saved to disk,
      changed: 0
    - id: p0.3
      at: the-ruling/3
      words: Each message has its own identity, chosen by
      changed: 0
    - id: p0.4
      at: the-ruling/4
      words: Only the process holding a message's lock sends
      changed: 0
    - id: p0.5
      at: the-ruling/5
      words: A message is never recorded in a conversation
      changed: 0
    - id: p0.6
      at: the-ruling/6
      words: A dashboard that stops before the message is
      changed: 0
    - id: p0.7
      at: the-ruling/7
      words: The thread's steps are worked out in the
      changed: 0
    - id: p0.8
      at: why-none-of-the-four-existing-lists-fits/1
      words: The recoverable failures of a boundary cover a
      changed: 0
    - id: p0.9
      at: why-none-of-the-four-existing-lists-fits/2
      words: The stop causes of a stopped run are
      changed: 0
    - id: p0.10
      at: why-none-of-the-four-existing-lists-fits/3
      words: The checks in follow-ups cover work a role
      changed: 0
    - id: p0.11
      at: why-none-of-the-four-existing-lists-fits/4
      words: The reasons a pull records are about ready
      changed: 0
    - id: p0.12
      at: why-no-existing-record-can-hold-it/1
      words: The conversation's record and its log are written
      changed: 0
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-29T16:49:54.962873Z
    reason: Section 6 said this design decides what the saved reading keeps until the architect revises rule 7 of the decision on saved log readings. That rule was revised on December 28, 2026 (its revision 6) and both build pieces are on main at 745ca96b2, so the section now points to the rule as the place it is settled. No ruling changes.
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-29T16:49:54.962873Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 114, for document-114.1 under the automatic approval policy
---
# A message sent from a document's page is kept until the conversation holds it, sent at most once, and shown at every step

Part of: overview > dashboard > document-tree-as-the-specification

## What this is for

On December 28, 2026 the operator asked about a passage on a document's page, refreshed the page before the answer came, and saw "Nothing has been said about this passage yet". The message was answered later, but it looked lost. This design settles how the message stays visible and is never dropped without a word. It answers the work item that asks for it, a message that shows in its passage's thread from the moment it is accepted (yoyodyne-s59m1).

It serves the goal that an owner can work from the document tree on the document page, and the standing goals of plain language and near autonomy.

## What happens today

Both build pieces have landed: keeping each accepted message (yoyodyne-s59m1), and showing how far each has got (yoyodyne-5qju6). The page now works as the sections below say. The rest of this section describes the page as it was before them, read at main 1cfeb4c41, because it is what the ruling answers.

- `AskAboutPassage` in `internal/cli/dashboardacts.go` answered the page at once, then sent the message in the background. The message waited there, in memory only, for as long as the Lead Product Manager's conversation was busy with another turn. A dashboard that stopped then lost it.
- Once the conversation was free, the message was written to its log before anything slow was read (`RecordMessage` in `internal/chat/messagerecord.go`). From then on it was safe, and `ReadPassageThread` in `internal/readmodel/passagethread.go` found it.
- The log said when a message ended without an answer (`message.unanswered`), and the conversation's record named each message whose answer was not finished. The thread read neither.
- What the page knew of a message on its way was a variable in `document.js`, which a refresh emptied. A failure before the message was recorded went only to the dashboard's own output.

So one stretch had no record at all: from the moment the page was told the message was accepted until the conversation held it. Everything after that was recorded and only had to be shown.

## The ruling

1. The dashboard may keep each accepted message in a file of its own until the conversation holds it. This is a new record of waiting work, and this design is the ruling that [the rule on such records](../decisions/invariants/new-waiting-records-need-a-ruling.md) asks for.
2. The file is written, and saved to disk, before the page is told the message was accepted. If it cannot be written, the act is refused and the page keeps the words in the box.
3. Each message has its own identity, chosen by the dashboard when it accepts the message. The identity is written with the message in the conversation's log.
4. Only the process holding a message's lock sends it, changes its file or removes it.
5. A message is never recorded in a conversation twice under one identity. Where the harness cannot tell whether it was recorded, it does not send it, and the thread says so and offers the words again.
6. A dashboard that stops before the message is recorded has not failed to send it. The file stays as it is, and the next dashboard sends it.
7. The thread's steps are worked out in the read model from the file, the log and the conversation's record. The page keeps none of them itself.

### Why none of the four existing lists fits

- **The recoverable failures of a boundary** cover a call that failed and may be made again while its caller is still running. Here nothing has failed, and the caller itself may be gone.
- **The stop causes of a stopped run** are about developer runs. No run is involved.
- **The checks in follow-ups** cover work a role owes, with a check for when it is done. No role owes anything here: the harness holds a person's words for seconds or minutes, and has to have them on disk before it answers him.
- **The reasons a pull records** are about ready work items not started. This is not a work item.

### Why no existing record can hold it

The conversation's record and its log are written only by the process holding the conversation, and the message waits exactly because another process holds it. Writing to either without that hold would give them a second writer.

## 1. The file

Each message is one file, `page-messages/<identity>.json`, in the product's own folder in the harness's state, beside `conversations`. It is not inside `conversations`, whose readers take the files they find there for conversations. It is written whole to a temporary file and renamed into place, as other state files are, and it is read and saved through `internal/recordjson`, as [records several builds share](../decisions/records-shared-across-builds.md) requires. The store is one new file in `internal/runstate`.

It holds:

- the identity: `page-` and 32 letters and digits from a random source;
- when the message was accepted, and the name of the person whose token sent it;
- the document, the passage's address and its identity where it has one;
- the role and agent it goes to;
- the message itself, as `PassageMessage` writes it, with secrets removed by the same means as the conversation's log;
- once sending has begun, the attempt (section 2);
- once it has ended without being recorded, when, the reason in words, and which of two endings it was: not sent, or not known.

The lock is a file beside it, `<identity>.lock`, held with the lock call the state folder already uses, so the system lets it go when the process ends. The dashboard that accepts a message takes the lock before it writes the file, and keeps it until the file is removed or an ending is written. A process that takes a lock reads the file again before doing anything. If the file has gone, it removes the lock file and stops there.

## 2. Sending it once

The message still goes through `converse`, as now. Under the hold on the conversation, in this order:

1. Where the file already names an attempt, settle that first, as below.
2. Write the attempt into the file: the conversation's identifier, and how many bytes its log holds now.
3. Record the message in the log. Its event carries the identity and the time it was accepted, in one new field.
4. Remove the file, then its lock file.
5. Take the turn, as now.

Only one process can hold the conversation, so nothing can record the message between steps 2 and 3.

**Settling an earlier attempt.** Read the named conversation's log from the byte the attempt names to its end, and look for the identity.

| What the log says | What is done |
| --- | --- |
| The identity is there | The message arrived. Remove the file and send nothing. |
| It is not there, and every line in that stretch was read | The message was not recorded. Send it now, with a new attempt. |
| The log is missing, is shorter than the attempt says, or has a line in that stretch that cannot be read | Write the ending "not known", with the reason. Send nothing. |

The same check follows step 3 when recording returns an error, because the error may come after the line was written.

A file with no attempt was certainly never recorded, so it is sent with no check. That is the ordinary case after a restart.

**Two messages in the same words.** The conversation takes words sent again within a day of an unanswered message as that message tried again, and does not record them twice. That stays. But where the message sent again has an identity, the log's `message.tried_again` line is always written and carries the new identity, whether or not another message came between. Otherwise the new identity would never reach the log, and the check above would take the message for one that never arrived.

## 3. Restarts, and two dashboards at once

A dashboard looks through the folder when it starts, and every 15 seconds while the folder holds a message with no ending that it is not itself sending. For each, oldest first, it tries the lock:

- lock held: another dashboard is sending it, so leave it;
- lock free, and accepted less than 24 hours ago: take it and send it, as section 2 says;
- lock free, and older: settle any attempt it names. Unless that shows it arrived or leaves it not known, write the ending "not sent", saying that no dashboard was running to send it for a day. The passage may have changed by then, so the owner decides whether it still needs asking.

This look is part of what this design permits. No other process looks, and reading a page never sends anything.

A message stays on its way, with no ending, when the dashboard is stopping, when the conversation is held by another turn, or while the harness's state is being moved to its new home. Any other failure before the message is recorded ends it as not sent, with the reason. It is not tried again by itself: the reason is shown, and sending again is one press.

The dashboard goes on refusing a second message to a role while one is on its way or being answered. It now also refuses while a file with no ending waits for that role, so the rule holds across a restart and the order of messages is kept.

An older build ignores the folder. If the dashboard goes back to one, the messages wait there until a newer build runs again.

## 4. What the thread says

`ReadPassageThread` also reads the folder. It reads the folder first and the logs after it, so a message moving from one to the other between the two reads is never missed. A message found in both is shown once, from the log. Lines in the log with the same identity are one message, and the replies after each are put together.

Each message of the owner's that carries an identity has one step, with the time it began:

| Step, in the page's words | Colour | How it is known | Time shown |
| --- | --- | --- | --- |
| On its way | amber | a file with no ending | when it was accepted |
| Being answered | blue | in the log and its answer not finished; and either it is the latest message there and the conversation is held, or a turn of that conversation begun after it is waiting for the provider | when it was recorded |
| Answered | green | in the log, a turn after it has completed, none is left open, and the conversation's record no longer names it as unanswered | when the last turn of the answer ended |
| Not sent | red | a file whose ending is "not sent" | when it ended |
| Not known if sent | red | a file whose ending is "not known" | when it ended |
| Not answered | red | in the log, and either `message.unanswered` names it with no later try, or its answer is not finished and nothing is answering it | when that was recorded, or when it was recorded in the log where nothing says |

The first three are the steps the Lead Product Manager decided. The last three are the ways a send fails. Every state is written as a word, and the colours follow [Dashboard styles](../parts/dashboard-styles.md#state-words). Messages from before this change have no identity and show no step.

The conversation's record names at most eight unanswered messages, and drops one after a day once another message arrives. So an answer cut short by a crash between two of its turns can read as Answered after that. This is accepted: every part of the answer that was given is still shown.

Under each of the three failures the thread gives the reason in words and what to do next, with a quiet button that puts the words back:

- **Not sent:** "This was not sent. Send it again when you are ready."
- **Not known if sent:** "It is not known whether this reached the Lead Product Manager's conversation. `yoyo chat` shows her conversation. Send it again if it is not there."
- **Not answered:** "This reached the Lead Product Manager, and her answer did not finish. Send it again to ask her again."

For a question, the button puts the question, and any highlighted words, back in the message box. For an edit, it opens the editor with the edit and its meaning. Nothing is sent until the owner sends it. Words already in the box or the editor are never replaced: the page says they are there, and leaves them. What is sent then is a new message with a new identity, naming the one it replaces. If that one still has a file with an ending, the dashboard removes the file once the new one is saved.

A file with an ending that nobody sends again is removed seven days after it ended.

**The line above the thread** never says that nothing has been said while the thread holds a message at any step. The page's own waiting variable and its limit of 15 minutes go: what it draws comes from the reading. Between the press and the dashboard's answer it says "Sending". If the dashboard cannot be reached, the page no longer says that nothing was sent, because it cannot know. It says "It is not known whether this was sent. This thread shows it if it was.", keeps the words in the box, and reads the thread again.

**A question about an open edit that goes to another role** is kept and sent the same way, and is shown in the passage's thread while it is on its way and if it fails. Once that role's conversation holds it, it leaves the thread, because the thread reads only the Lead Product Manager's conversations. The page already says where that role's answer is read.

## 5. What shows without opening the thread

While a message about a passage is on its way or being answered, the passage carries the words **Answer on its way** beside it, and the button that shows a hidden conversation says the same. Both go when no message about it is at either step. The reading that names a document's passages with threads carries this for each passage, so the page works nothing out. A passage whose only message is on its way counts as having a thread.

The page asks for its document's threads every 30 seconds today. While any passage has an answer on its way, it asks every 10 seconds.

[The document page's design](document-tree-as-the-specification.md#7-the-document-page) names this as one of the four marks an unselected passage may show, and gives the check a reviewer makes of it.

Every session that may read a thread sees these messages, as it sees the rest of the thread.

## 6. The saved reading of the log

[The decision on saved log readings](../decisions/kept-log-readings-are-bounded.md), rule 7, says what the thread's saved reading keeps, and that decision is where it is settled. This design needed one thing added to it, and the rule now says so: the reading also keeps every `message.unanswered` line. There are few, each names its message by number, and one can come after another message has already closed the answer it is about. The names of the saved reading changed when this was built, so a copy kept by an earlier build is read again. The limits did not change.

## 7. The record of the act

The record of an act reads "a question" and "an edit". Today it writes "an" before both.

## Build pieces

The whole is about 1,050 changed lines, more than the 600 the item expected, so it is two pieces. The second starts after the first has landed.

1. **Kept, sent once, and read back.** The store and its lock; the identity in the log; sending and settling an attempt; the look at start and every 15 seconds; the steps in the read model and in both thread readings; the saved reading; the wording of the act's record. The page draws a message still on its way as it draws any other, because the reading now holds it, so a refresh no longer loses it. About 600 changed lines.
2. **The page shows every step.** The step and its time on each message, the three failures with their words and buttons, the mark on the passage, the words on the button, and the end of the page's own waiting variable. About 450 changed lines.

Tests of the first piece, in Go:

- a dashboard stops before the attempt is written: the next one sends the message once;
- it stops after the attempt and before the message is recorded: the next one sends it once;
- it stops just after the message is recorded, with the file still there: the next one sends nothing and removes the file;
- the log cannot be read past the attempt: nothing is sent, and the thread says it is not known;
- two dashboards look at one message at the same moment: one line in the log;
- a dashboard that is stopping writes no ending;
- a message accepted more than a day ago is not sent, and says so;
- the same words sent again after a failed answer reach the log under the new identity;
- each step in the table of section 4, and a message found in both the folder and the log shown once;
- a file that cannot be written refuses the act.

Browser tests of the second piece, at computer and phone sizes: a question and an edit are each sent, the page is reloaded before either is recorded, and each still shows with its step; the mark and the button's words come and go; a failure shows after a reload and puts its words back without replacing words already written; and the line above the thread never says that nothing has been said while a message is there.

## What was considered and not chosen

- **Keep the waiting message in the browser.** Another tab or browser would not see it, and nothing would send it after the dashboard restarts.
- **Keep the file until the answer is finished.** The log and the conversation's record already hold everything from the moment the message is recorded. A file kept longer would be a second account of the same thing.
- **One file for all waiting messages.** Two dashboards run at once while the harness moves to a new build, and both would write to it. One file for each message gives each a single writer.
- **Tell a message already sent by its words.** The same question can be asked twice on purpose, and the check would drop the second.
- **Send a message again by itself after its answer was cut short.** Her unfinished turn may already have changed something, such as admitting work, and a second turn could do it twice. The owner sees what was said and decides.
- **Send a message again when it is not known whether it arrived.** The Lead Product Manager decided against it: a question shown as uncertain costs one press, while a repeated edit could be acted on twice.
