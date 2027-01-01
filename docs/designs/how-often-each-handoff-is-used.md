---
id: how-often-each-handoff-is-used
kind: design
title: The Workflow page shows which handoffs were really used in the last day, week or month, and how often
supports:
    - v1-goals
    - workflow-diagrams
built: proposed
parent: workflow-diagrams
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2027-01-01T20:54:02.960897Z
    reason: Answers the operator's question of January 1, 2027 about showing which handoffs were really used and how often (yoyodyne-q9f37). Use is counted from the records the harness already keeps, under the identifiers of the one list of handoffs, with no second log. It says what counts as one use, how not used is told from not recorded, what it costs, and names four pieces to build. It is a document of its own under the workflow picture's design, which is near its size limit and has an earlier revision still waiting to be sent.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2027-01-01T20:54:02.960897Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 563, for document-563.1 under the automatic approval policy
---
# Which handoffs were really used, and how often

Part of: overview > configuration > workflow-diagrams

## What this is for

On January 1, 2027 the operator asked about the Workflow page: "What about a filter that shows paths that have been taken in the last 24h, week, etc?" He then asked whether the right data is there, and whether it could show how often each path is used, for example by the thickness of the arrows.

The page says who may hand work to whom. This design adds what really happened: which of those handoffs were used in a chosen time, how often, and when last. The work is the item for that filter (yoyodyne-q9f37). The Lead Product Manager settled there how it behaves for the reader, and this design keeps every one of those decisions. It adds one thing to them, a checkbox that hides arrows not used.

It sits under [the design for the picture of the workflow](workflow-diagrams.md). Nothing here is built. What it says about the code was read at main b0cb20e89 on January 1, 2027, and no test was run.

## The answer in short

**The harness reads the records it already keeps, and keeps no separate log of handoffs.** Every act that hands work over already writes a record of itself: an action in a conversation, a reviewer's verdict, a stopped run, a change the merge queue sent back. Each has a time and an identifier of its own. Counting those records gives a month's view on the first day, and nothing has to be kept in step with them.

Where a record is written but does not say enough to tell one handoff from another, that same record gains one field naming the handoff. Until then the page says that the use of that arrow is not recorded.

## Rules that must hold

1. **The list of handoffs stays the one place that says which handoffs there are.** Use is counted under its identifiers. Use decides how an arrow is marked, and never which arrows there are.
2. **A use is read from the record of the act itself.** No second record says that a handoff happened.
3. **Not used, and not recorded, are different answers.** An arrow whose use cannot be told is never described as unused.
4. **Opening the page reads none of this.** Use is asked for only when the reader chooses a time.
5. **Reading it changes nothing and calls no AI provider.** A saved reading may be written, and losing it costs only time.
6. **The page is given counts and times and nothing else about what was handed over.** No message, item, person, account or conversation is in the answer.

## Where each use is read from

| The record | Which handoffs it shows | What tells one from another |
|---|---|---|
| the actions carried out in each conversation's log (`tracker.action.applied`) | work admitted, work finished, an item that waits for a design, a report that needs the operator, and every decision of the development manager | the act and the word of the decision, which the list already holds for each handoff; then the executor, label or reason in the action |
| the other lines of that log: questions raised, work proposed, reports, lane reports, documents written, and messages from a person | what a conversation hands over by a block, and what the operator says to the Lead Product Manager | the kind of line, and the facts in it |
| the log of proposed changes to documents | changes proposed by a run and by a conversation | who proposed it, and who decides it |
| the record of each recurring pass | a pass that was asked for, and the daily review of unmet goals | who asked, and which task it was |
| a run's log, for its reviews (`review.completed`) | a change or a document to judge, what to fix, and an approved change | whose run it is, and the verdict |
| a run's record | a stopped run, an item that cannot be met, a conflict given back, a landed design that names pieces, a pull request or a branch for a person | the field that records it |
| the merge queue's record | the review of a change combined with the target branch, and a change sent back | what became of it, from the closed list the queue keeps |
| the record of outside messages | a message that starts work, and one that asks a question | what was done with it |

**One function for each kind of record** takes a record and gives the handoffs it shows, each with the box that gave, the box that took, the time, and the identity of the use. They stand together in one package beside the list. For an act in a conversation the function searches the list by the act and the decision, so nobody writes that link twice. For the other records the link is written once, in that function.

### What needs something new

These records are written today and do not say enough:

- what the Lead Product Manager decided about a stopped item, because an ordinary change to an item looks the same;
- a comment on a pull request, what a team said on its own, and a target branch that cannot be brought up to date with the team's, because each is a report like others the harness files;
- a team's pull request closed without being merged;
- a version of a document held for the development manager.

Each of those records gains a field that names the handoff, set by the code that hands the work over. **Every record of that kind carries the field, and says none where nothing was handed over.** That is what dates it, as the section on the three answers says. The piece that reads a record may find another that does not say enough. It joins this list, and the run's summary says so.

### What cannot be recorded

No handoff on the list is beyond recording, because every one is given by something the harness does or sees. Two things about them cannot be told:

- **Whether the operator or the operator's assistant typed a message.** The log says that a person sent it and from where: the console, the command line, Slack or the dashboard. It does not say who was typing. So the page says: "This figure includes messages the operator's assistant sent in the operator's name." A mark the assistant would set on its own messages is not chosen, because a message sent without it would be counted as the operator's and nobody would know.
- **What a person does outside the harness,** such as merging a branch by hand. The list has no such handoff. The one it has, the branch given to a person, is recorded when it is given.

## What counts as one use

**One use is one thing handed over once.** Its identity is the handoff, and the identifier the record gives what was handed over. Two records with the same identity are one use, at the time of the first.

| What is handed over | One use is | So these are not counted again |
|---|---|---|
| a change or a document to judge | one verdict | a review begun again because the AI session ended without a verdict |
| what to fix | one verdict that asks for changes | the developer's session started again on the same findings |
| an approved change | one verdict that approves it | each try at landing it |
| a change combined with the target branch | one verdict on one candidate, however many changes it holds | a check of the candidate made again |
| an act in a conversation | one action carried out | an action refused or failed |
| a document written | one document identifier | the lines written when it is returned, or taken over by a new conversation |
| a stopped run | one stop, by its place in the run's record | the same stop listed again after a restart |
| a message, a question, a report, a proposed change | its own identifier | its delivery tried again |
| a pass that was asked for | the request | the pass started again |

A review is counted when its verdict arrives, so one going on now is not counted yet. A second reading kept only for comparison is never a use, because it decides nothing.

## Which box a use belongs to

- **An act in a conversation belongs to the agent that conversation is recorded for.** That tells one program manager from another.
- **Work inside a run belongs to the agent that does that role's work now,** which is the box the arrow is drawn to.
- **A request for a pass names the program manager it is for.**
- **An agent no longer configured has no box.** Its uses are not added to another's. A line under the picture says how many uses in that time were by agents that are no longer configured.
- **A use on an arrow the configuration no longer gives** is counted in the same line, and no arrow is drawn for it.

## Three answers, and when a record begins

| Answer | When |
|---|---|
| used 12 times, last at 14:05 PST on January 1 | at least one use in the chosen time |
| not used in this time | its record covers the whole of the chosen time and has no use in it |
| not recorded | nothing tells its use, or the record could not be read, and the page says which |

Where a record covers only part of the time, the page gives what it found and adds from when: "used 3 times since 09:10 PST on December 30, when the record begins". Where it found nothing it says: "not used since then; nothing is known before".

- **A record read as it is** begins with the oldest run or conversation the harness holds. A new project, with neither, is told: "Nothing is recorded yet."
- **A record that gained the field** begins just after the last record of its kind without the field. So a build that does not know the field and writes one more record moves the beginning forward, and its record is never taken to say that nothing happened.

Where one arrow stands for several handoffs, it gives the sum of those recorded. If one of them is not recorded, it says: "at least 12; one of its 3 handoffs is not recorded". The list and the open box give each handoff by itself.

## What the reader sees

**A choice named Used in** stands beside Show and the choice of roles: any time, the last 24 hours, the last 7 days, the last 30 days. The page opens on any time, which draws what it draws today. The choice is kept over a reload as the path is.

- **It works with the other two choices.** The path and the roles decide which arrows are drawn. The time decides how each is marked. Every box stays.
- **Arrows not used stay in the picture,** drawn lightly. A checkbox, Hide arrows not used in this time, takes them out. It is off at first, and it never hides an arrow whose use is not recorded. The line that counts the arrows left out counts these too. The operator asked for the paths that have been taken, and this shows them alone without making an unused arrow vanish unasked.
- **Changing the time moves nothing.** Boxes, arrows and labels keep their places.
- **While the figures are being read,** the arrows are drawn as for any time and a line says so. If the reading fails, the line says why and the picture stays.

### How often, in four steps

| Step | Line |
|---|---|
| not used | thin, with dashes |
| 1 to 9 times | thin and whole |
| 10 to 99 times | medium |
| 100 times or more | thick |

The steps are the same for every time chosen, so a line of one thickness always means the same number. They are not in proportion, because the busiest arrows are used hundreds of times for each use of the rarest. An arrow whose use is not recorded is dotted. A key beside the choice shows each line with its words.

**The number is always in words too:** in what a screen reader says of the arrow, in the sentence for the chosen arrow, and in the list under the picture. It is not written on the label, because a label that changed its size would move the picture.

**The chosen arrow is no longer marked by thickness.** It keeps its own thickness, has a line along each side of it, and its label gets a strong border. The list goes on marking it as pressed.

### From the command line

`yoyo workflow draw --used day`, `week` or `month` adds the same words to the text and the same lines to the SVG. Both the command and the page read one reading in the read model.

## What it costs, and how it stays quick

**Opening the page costs nothing more.** The figures have an address of their own, asked only once a time is chosen. One answer holds all three times, so changing between them asks nothing.

**Each record is read once.**

- **Conversation logs** go through the reading that keeps a short summary of each line (`ShortenedEvents` in `internal/runstate/shortenedevents.go`). It is kept on disk, reads only what was added since, and is held to [the limits for saved readings of conversation logs](../decisions/kept-log-readings-are-bounded.md). The summary is the handoff, the boxes, the time and the identity, and never the words.
- **Runs** are chosen through the run index, by those that ended in the last 30 days or have not ended. What an ended run shows never changes while its files do not, so its uses are saved in one file with the other saved readings, beside the stamps of the record and the log they came from. A run in progress is read each time, and its log only from where the last reading stopped.
- **The merge queue's record, the proposed changes, the passes and the outside messages** are read as their own readers read them now.

The supervisor makes the first reading as a new build starts, where it already makes the others (`KeepOwnerMessageLogs`). So the reader does not wait for a month of logs. Once the saved readings are there, the answer takes under two seconds on this project, which the piece that saves them measures and reports.

**Size.** By the assistant's count, this project hands work over about 2,400 times in a week. That is about 10,000 uses in 30 days, at about 100 bytes each, or 1 MB. Uses older than 31 days are dropped from the saved file. The new field adds a few words to records already written.

## Restarts, failed writes and two builds at once

- **A restart loses nothing,** because the count is read from the acts' own records.
- **A write that fails** is the act's own record failing, and the code that writes it deals with that as it does now. The count can then be one short. It is never one over.
- **The saved file** holds back no work and remembers nothing that is owed, so it is not a record of waiting work. It is written whole under a lock of its own. One that is missing, cut short or in another format is made again from the records. Its name carries its format, so two builds that differ keep one each and do not go on replacing the other's.
- **The new field** is one an older build can do without, under [the rules for records several builds share](../decisions/records-shared-across-builds.md). It is added to a record the harness already writes, through that record's own way of saving.

## What changes in the design above this one

Two passages of [the design for the picture](workflow-diagrams.md) were written before this was asked for. Its next revision changes them, and until then they read as follows.

- **"No running counts"** goes on ruling out what is running now, which is on the front page. It does not rule out how often a handoff was used in a time the reader chooses.
- **The refusal of arrows worked out from past runs and conversations stands.** A new project would have none, and one with no stopped run would lack that arrow. Here the past marks an arrow the configuration already gives, and a project with no past sees the whole picture.

## The alternatives

| Alternative | For it | Why it is not chosen |
|---|---|---|
| a log with one line for each handoff, written as it happens | every use named exactly, and one simple reader | a second record of acts already recorded, which can differ from them; a write in every place that hands work over; and nothing to show for the first month |
| both that log and the old records | a month at once, and exact names later | two ways to count one thing, which would have to agree on the day they meet |
| the boundaries each run crossed in its workflow definition | small, with a time for each | a project can turn that off, and it knows nothing of conversations |
| the log of what each AI call cost | one file, with the role | a call tried again is another line, and it does not say what was handed over |
| thickness in proportion to the number | no steps to explain | one busy arrow would make every other look the same |
| hiding arrows not used as soon as a time is chosen | fewer arrows at once | the reader could not tell an unused arrow from one the configuration does not give |

## What to build

In this order. Sizes are changed lines, code and tests together.

| Piece | What | Size |
|---|---|---|
| 1 | **Use read from conversations.** The package with its functions for conversation logs, proposed changes and passes; the identity of a use; the three answers; the reading in the read model; and `--used` on the command, in words. Everything else says that it is not recorded. | about 600 |
| 2 | **Use read from runs, the merge queue and outside messages,** with the saved file, and the first reading made by the supervisor. | about 550 |
| 3 | **The choice on the page.** The time, the four steps and their key, the new mark for the chosen arrow, the checkbox, the list, the same lines in the SVG, browser tests, and the guide to the page. | about 550 |
| 4 | **The field on the records that do not say enough,** and the reading of it. | about 350 |

Piece 3 follows the choice of roles (yoyodyne-xqbok), because both change the same code of the page. It needs pieces 1 and 2, so that the busiest arrows have figures when the operator first sees it. Piece 4 can come at any time after piece 1. Until it lands, the page says of those arrows that their use is not recorded.

The figures for one arrow in the panel of an open box are part of piece 3, where that panel is on main by then.

## The tests that hold it

- **Every handoff is counted, or says why not.** Each entry of the list is already crossed by a test that carries real work through the real code. After the work is carried, a second check reads the records that test left and finds exactly one use, of that entry, between the same two boxes. An entry with no such check has to be on a short list with the reason its use is not recorded, which is the reason the page shows. A new handoff on neither fails.
- **A retry is one use.** A review ended without a verdict and made again, a stop listed again after a restart, and a document returned to its author each give one.
- **Two program managers** that do the same act are counted apart.
- **The beginning of a record.** A record without the field, written after some that have it, moves the beginning forward, and the answer before that is not known.
- **The same answer with and without the saved file,** which is also cut short and written in another format.
- **Only what was added is read** the second time, counted in bytes.
- **Opening the page asks for no figures,** in a browser test.
- **Nothing private is in the answer.** A project whose records are full of names, messages and accounts gives none of them.
- **In the browser,** on a phone, a tablet and a desktop window, in both colour schemes: each step and each of the three answers is told apart without colour, the chosen arrow is told from the busiest one, and no box or label moves when the time changes.

## What a reviewer can check

- No code outside the package beside the list says which record shows which handoff.
- No new log or other record says that a handoff happened.
- With any time chosen, the page and the SVG are the same as before this was built, except for the mark of the chosen arrow.
- The words for not used and not recorded are never given for the same arrow.
- The line about the operator's assistant is shown wherever the operator's messages are counted.
