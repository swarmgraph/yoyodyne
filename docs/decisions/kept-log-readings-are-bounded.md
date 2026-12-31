---
id: kept-log-readings-are-bounded
kind: decision
title: Saved readings of conversation logs are limited by age and size in every process
supports:
    - v1-goals
covers:
    - internal/runstate/eventsoftype.go
    - internal/runstate/savedeventreadings.go
    - internal/runstate/turnsasked.go
    - internal/runstate/turnsasked_test.go
    - internal/readmodel/passagethread.go
checked_at: 1438a436b3466762277c0b51d2b61bee05ed6d3d
built: built
parent: dashboard
passages:
    - id: p5.1
      at: decision/1
      words: 'The fix lands as it is: a dashboard'
      changed: 5
    - id: p5.2
      at: decision/2
      words: A saved reading that nothing has asked for
      changed: 5
    - id: p5.3
      at: decision/3
      words: All the saved readings in one process together
      changed: 5
    - id: p5.4
      at: decision/4
      words: A reading larger than 64 MiB on its
      changed: 5
    - id: p5.5
      at: decision/5
      words: A dropped reading is read again the next
      changed: 5
    - id: p5.6
      at: decision/6
      words: When a process drops readings to keep under
      changed: 5
    - id: p5.7
      at: decision/7
      words: A reading is also kept on disk, in
      changed: 5
    - id: p5.8
      at: decision/8
      words: The thread beside a passage on a document's
      changed: 6
    - id: p5.9
      at: decision/9
      words: All seven rules are built, and a review
      changed: 5
    - id: p5.10
      at: decision/10
      words: The limits are held in code, as limits
      changed: 5
evidence:
    - name: the thread is read in steps and only what was added is read
      passage: p5.8
      kind: check
      names: test
      test: TestAReadingOfTurnsInStepsReadsOnlyWhatWasAppendedAndAnswersAsTheWholeLog
    - name: the thread read in steps is the thread of the whole log
      passage: p5.8
      kind: check
      names: test
      test: TestAThreadReadThroughTheStoreInStepsIsTheThreadOfTheWholeLog
    - name: a new process takes up the copy of the thread kept on disk
      passage: p5.8
      kind: check
      names: test
      test: TestANewProcessTakesUpTheSavedReadingOfTurns
    - name: every turn of an answer and every unanswered message is kept
      passage: p5.8
      kind: check
      names: test
      test: TestAReadingOfTurnsKeepsEveryTurnOfAnAnswerAndMarksWhereItEnds
    - name: the thread is held to the same memory and disk limits
      passage: p5.8
      kind: judgment
      names: turnsAsked in internal/runstate/turnsasked.go reads through keptRead in internal/runstate/eventsoftype.go, the function the readings of event types use, which applies the memory and disk limits. Look for a way of reading the thread that goes round it.
status: active
revision: 7
changed:
    action: amended
    by: architect
    at: 2026-12-31T02:11:25.163021Z
    reason: 'Names what shows rule 7 true, the thread beside a passage, which had no evidence named: four tests, and one place to look in the code for the shared limits. Read at main 1438a436b. The text is unchanged. Part of step 4 of correcting the documents whose built marks or text are wrong (yoyodyne-hczrn).'
approved:
    policy: approvals.designs
    revision: 7
    by: harness
    at: 2026-12-31T02:11:25.163021Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 292, for document-292.1 under the automatic approval policy
---
# Saved readings of conversation logs are limited by age and size in every process

Part of: overview > dashboard

Decided on December 13, 2026 by the architect, from the reviewer's warning on the fix for the dashboard's status reading that never returned on a 280 MB conversation log (yoyodyne-qjolo). Read from main at commit d622d799 and from that fix's change at commit 8aa42ad9. Brought up to date on December 25, 2026 against main at commit 960ac65b, where two things it described had changed; see [What changed since](#what-changed-since).

## What was found

The fix makes `ConversationStore.EventsOfType` in `internal/runstate/eventsoftype.go` save what each reading of a conversation's log found, keyed by the log's path and the event types asked for, and read only what was added to the log since. The saved readings are shared by the whole process and held for its whole life, with no limit on how many are held or how large they are.

That cost is not limited to the dashboard. Every process that builds the full status picture (`readmodel.ReadStanding`) asks for these readings. The dashboard builds it every ten seconds. The scheduler builds it at least every five minutes while epics are named ([the scheduler's reuse of one status picture](reading-epic-events-between-changes.md)). When this was decided, one of the readings kept every reply a role had written in all of its conversations, so what was saved grew with the product's history and not with the work in flight.

## Decision

The fix lands as it is: a dashboard that spins a whole core and shows a picture hours old costs more than memory that has not yet grown. A follow-up limits the saved readings, under these rules.

1. A saved reading that nothing has asked for in 30 minutes is dropped. The slowest regular reader, what the spend accomplished, asks every fifteen minutes, so 30 minutes keeps every reading still in use. Readings are dropped when the process asks for one, not on a timer: each time the process asks for any reading, it first drops every saved reading not asked for within the limit. In a process that asks for nothing, an old reading stays in memory until the next request. That is accepted because the size limit in rule 2 holds the whole time, and because the dashboard asks every ten seconds and the scheduler at least every five minutes. A timer was not chosen because it would add a running task to every process to free memory the size limit already caps.
2. All the saved readings in one process together hold at most 64 MiB, counted as the length of the log lines each one kept, as they stood in the log. When saving a reading would go over that, the readings asked for longest ago are dropped until it fits.
3. A reading larger than 64 MiB on its own is answered but not saved.
4. A dropped reading is read again the next time it is asked for: from the copy kept on disk where one still matches the log, as rule 6 says, and otherwise from the start of its log. The answer is the same as if it had been saved; only the time taken differs.
5. When a process drops readings to keep under the size limit, it writes one line to its own log saying how much is saved and how many readings were dropped, at most once an hour, so a limit that is too small for the product is visible.
6. A reading is also kept on disk, in the product's `kept-readings/conversations` folder beside its other kept summaries, so a new process reads only what was added to the log since some process last kept it. A copy is used only where the log still begins with the bytes it was read from; a copy that is missing, unreadable, from another version, or no longer matching is ignored and replaced, which costs a longer read and never a different answer. A copy is written again only once at least 1 MiB more of the log has been read, and a copy over 64 MiB is not kept, so the next process reads that log from its start. These limits are in `internal/runstate/savedeventreadings.go`.
7. The thread beside a passage on a document's page (`readmodel.ReadPassageThread`) reads the Lead Product Manager's conversation logs through a saved reading under rules 1 to 6, never by loading each log whole. The page asks again every 4 seconds while a reply is pending, and her log holds thousands of turns, so a whole read on every request grows with her history and not with the thread. Its saved reading keeps only what the thread shows: each message sent from the page, and after it every reply, the end or failure of every turn, up to the next message in her conversation, which is kept only as a mark with nothing of what it said, to show the answer ended. It also keeps every line saying that a message ended without an answer (`message.unanswered`), wherever the line falls: there are few, each names its message by number, and one can come after a later message has already closed the answer it is about. One message from the page can be answered over several turns, because each later turn hands her back what the turn before asked for, so the reading does not stop at the end of the first turn. Between reads it carries only whether the latest message in her conversation was one from the page, so the next read carries on from where the last one stopped and gives the same thread as reading the log whole. It counts toward the same memory limit and is kept on disk the same way. Asking `EventsOfType` for the kinds of event the thread reads was rejected: her replies are most of her log, so that reading would be nearly as large as the log and soon past the 64 MiB a reading may be saved at, which would bring the whole read back on every request. Decided on December 27, 2026, from the developer's warning on the piece that makes asking and editing real on the owner document page (yoyodyne-5hiji.3). That piece landed loading each log whole; the follow-up for the thread's reading (yoyodyne-l52x3) built this rule as `ConversationStore.TurnsAsked` in `internal/runstate/turnsasked.go`, the fix for the thread stopping after the first part of an answer (yoyodyne-7qviq) made it keep every turn of an answer, and the work that shows a sent message at every step (yoyodyne-s59m1) made it keep the lines for messages that went unanswered.

All seven rules are built, and a review of a change to this code checks against them. Rules 1 to 5 were the follow-up's (yoyodyne-gl9ap); rule 6 came with the change that made `yoyo status --json` meet its ten seconds (yoyodyne-wy1zt); rule 7 came with the follow-up for the thread's reading (yoyodyne-l52x3) and the fix for the thread stopping early (yoyodyne-7qviq). Rule 7's tests are in `internal/runstate/turnsasked_test.go`: the thread read in steps, wherever the steps fall, equals the thread read from the whole log and reads only what was added since; a new process takes up the copy kept on disk; and an answer is kept across every turn it takes, with the next message that is not the page's kept only as a mark.

The limits are held in code, as [limits held in code](limits-held-in-code.md) records, and are changed by a revision of this record, not by configuration. The memory limits in rules 1 to 3 hold for each process; the copies on disk are limited one by one, by rule 6, and not in total.

## What changed since

Two things this record first said stopped being true on main, and the rules above now say what holds.

- **Nothing was written to disk.** It first said a restarted process starts with nothing saved and reads each log once from its start. `yoyo status` is a new process on every call, and reading every conversation log whole on each call cost six of the twenty-six seconds one call spent on this repository's own factory. So the change behind rule 6 keeps each reading on disk too. A restarted process still starts with nothing in memory; it takes the reading up from disk where the copy still matches.
- **The reading of every role reply is gone.** Status once found the epic commands roles asked the operator to run by reading every reply a role had written. Since the change that reads those commands from filed reports (yoyodyne-jqye), status finds them in the reports, and the conversation logs are read only for the document and question events in `internal/readmodel/epicconversations.go`. The question this record left open about that reading has no subject now.

## Rejected

- **Saving nothing.** The dashboard would read every conversation log whole every ten seconds again, which is the fault the fix repaired.
- **Saving only in the dashboard process.** The scheduler builds the same picture and gains the same saving. A second way of reading the same logs, chosen by which process is running, would give two code paths for one answer.
- **Limiting the number of saved readings rather than their size.** One reading can be far larger than hundreds of others together, so a count limits nothing that matters.
- **Keeping only memory and accepting the slow first read in every new process.** It is what this record first said. It made every `yoyo status` call read the whole of every conversation log, which is why rule 6 was added.

## How it is checked

Tests with a clock and a size limit the test can set:

- a reading not asked for past the age limit is read again at the next request;
- saving readings past the size limit drops the one asked for longest ago first, and the total stays within the limit;
- a single reading over the limit is answered correctly and is not saved;
- after any drop, the answer equals the answer from reading the log whole;
- a drop for size writes its line to the process's log at most once an hour;
- a new process given a matching copy on disk reads only what was added to the log since, and gives the same answer as reading the log whole;
- a copy that no longer matches the log's beginning, or is from another version, is ignored, and the answer equals reading the log whole.
