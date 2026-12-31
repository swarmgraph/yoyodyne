---
id: reports-and-asks
kind: part
title: 'Reports and asks: how a role says what it noticed, and how one role asks another'
covers:
    - internal/report
    - internal/exchange
checked_at: 6cecdb594a4b884712041a010a130ee4a0dc781f
built: partly built
parent: overview
passages:
    - id: p4.1
      at: rules-that-must-hold/1
      words: 'Reports:'
      changed: 4
    - id: p4.2
      at: rules-that-must-hold/2
      words: One block per reply, at most 5 reports,
      changed: 4
    - id: p4.3
      at: rules-that-must-hold/3
      words: An unknown field or trailing text refuses the
      changed: 4
    - id: p4.4
      at: rules-that-must-hold/4
      words: A report may be for the Lead Product
      changed: 4
    - id: p4.5
      at: rules-that-must-hold/5
      words: A handling needs a reason of at most
      changed: 4
    - id: p4.6
      at: rules-that-must-hold/6
      words: Waiting reports are worked through oldest first, by
      changed: 4
    - id: p4.7
      at: rules-that-must-hold/7
      words: Status and the reports listing count the waiting
      changed: 4
    - id: p4.8
      at: rules-that-must-hold/8
      words: A listing says, for each report, how many
      changed: 4
    - id: p4.9
      at: rules-that-must-hold/9
      words: A report that says again what a standing
      changed: 4
    - id: p4.10
      at: rules-that-must-hold/10
      words: A report the harness files itself names its
      changed: 4
    - id: p4.11
      at: rules-that-must-hold/11
      words: A digest is filed only by a program
      changed: 4
    - id: p4.12
      at: rules-that-must-hold/12
      words: 'Asks:'
      changed: 4
    - id: p4.13
      at: rules-that-must-hold/13
      words: One ask per block, read as strictly as
      changed: 4
    - id: p4.14
      at: rules-that-must-hold/14
      words: Opening an exchange names the role asked, and
      changed: 4
    - id: p4.15
      at: rules-that-must-hold/15
      words: An ask naming the operator opens no exchange.
      changed: 4
    - id: p4.16
      at: rules-that-must-hold/16
      words: Each exchange copies its round limit when it
      changed: 4
    - id: p4.17
      at: rules-that-must-hold/17
      words: At most 4 exchanges across a product have
      changed: 4
    - id: p4.18
      at: rules-that-must-hold/18
      words: An exchange names at most 32 records, each
      changed: 4
    - id: p4.19
      at: rules-that-must-hold/19
      words: Records a round may name are a closed
      changed: 4
    - id: p4.20
      at: rules-that-must-hold/20
      words: A round is written down before the answering
      changed: 4
    - id: p4.21
      at: rules-that-must-hold/21
      words: An answer with any harness block opening a
      changed: 4
    - id: p4.22
      at: rules-that-must-hold/22
      words: Each exchange is carried by one process at
      changed: 4
    - id: p4.23
      at: rules-that-must-hold/23
      words: Each round records what it cost and what
      changed: 4
    - id: p4.24
      at: rules-that-must-hold/24
      words: Wherever an exchange is shown, its rounds and
      changed: 4
evidence:
    - name: report refusal reasons
      passage: p4.3
      kind: judgment
      names: The reasons listed match Entry.problems in internal/report/report.go and epicCommandProblems in internal/report/epiccommand.go.
status: active
revision: 4
changed:
    action: amended
    by: architect
    at: 2026-12-31T06:00:20.200597Z
    reason: The list of reasons a report is refused left out the epic and epic_command checks in internal/report/epiccommand.go and the missing-message check, as read at 6cecdb594a4b. Other rules are shortened only to stay within the size limit.
    outcomes:
        - passage: p4.3
          outcome: already-true
          names: report refusal reasons
        - passage: p4.7
          outcome: wording-only
        - passage: p4.8
          outcome: wording-only
        - passage: p4.11
          outcome: wording-only
    impact:
        passages:
            - passage: p4.3
              answers:
                - item: yoyodyne-xqysy
                  why: 'None of the four reasons applies: the passage now states refusals the code already makes, so the document piece covering Slack and reporting loses nothing it depends on and no running work changes.'
        follows:
            - 'Nothing follows: the text now states refusals the code already makes.'
approved:
    policy: approvals.designs
    revision: 4
    by: harness
    at: 2026-12-31T06:00:20.200597Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 160, for document-160.1 under the automatic approval policy
---
# Reports and asks between roles

Part of: overview

This describes two parts as main e106835d5c88 holds them: how a role reports something it noticed, and how one role puts a question to another. They sit together because an ask that runs out of rounds ends as a report, and the same passes read both.

## What the part does

Reports. A report is something a role noticed while its own work went on: a risk it worked around, an assumption that may not hold, a defect outside its work. It is kept beside the work and never on it. Nothing waits on a report, and the run or turn that filed it ends exactly as it would have. The role writes a severity, a message, and optionally the role it is for, the standing report it repeats, or an epic and the `yoyo epic add` or `remove` it asks the operator to run (`epiccommand.go`). The harness adds the rest: the role and agent, the run or conversation, the work item, the epic the item was in, the harness build, the project, the time, and the work items the message names. Once filed, a report is never changed. What became of it is a separate record, a handling, written later by whoever dealt with it. A program manager files one report per pass in a fixed shape, its digest, carrying everything it has to say outside its lane.

The harness files some reports itself, each time a check it runs on a schedule finds the same thing again; maintenance's warning that the tracker is past its limits is filed hourly while it lasts. How those repeated filings are counted is a rule below.

Asks. An ask is one role putting a question to another through the harness, and the whole thread, called an exchange, is kept where the operator can read it. The asking role writes one block. The harness records the round, reads any records the question names, invokes the answering role in a session of its own, checks what came back, records it, and hands it to the asker inside the reply it was writing. The asker then asks again in the same thread or closes it with what it took from it.

## Rules that must hold

Reports:

- One block per reply, at most 5 reports, the block at most 16 KiB, a message at most 4 KiB. Severity is critical, warning or note. In plain text a critical report is marked with two exclamation marks, a warning with one, and a note with nothing.
- An unknown field or trailing text refuses the block. A report is refused only for what cannot be accepted as written: no message or one past the limit, an unlisted severity, an addressee that is not a role, or a faulty epic step: `epic` or `epic_command` alone, a command that is not a complete, placeholder-free `yoyo epic add` or `remove` for that epic, or either on a report with a digest or addressee. Nothing is refused for lack of a reader. In a run it is refused alone, and its text, cut to 4 KiB with the cut said, goes with the reason into the closing lines and the item's notes. A filed report that no pass will read is printed there too, whole.
- A report may be for the Lead Product Manager, the architect, the development manager or a program manager, and never the operator. A report naming none waits on the Lead Product Manager, and so does one for a program manager. Where the role a report waits on has no recurring pass enabled, the Lead Product Manager's pass reads it instead and is told why. Where she has none either, status names it as waiting on a person.
- A handling needs a reason of at most 4 KiB. It may map up to 10 requests, each one line of at most 512 bytes with exactly one answer: covered by an item, admitted as one, or declined. A handling may say the operator has to act, and then needs a reason from his closed list; under credential it also says which secret or account. A missing ability to read an outside system is a defect for the Lead Product Manager and never his. Where a report has been handled more than once, the latest handling counts.
- Waiting reports are worked through oldest first, by filing time and then identifier. Each reader keeps a position and a record of what it was shown. The position moves only over what the walk showed. A critical report is shown wherever it sits. When the walk reaches the end it starts again from the beginning for anything the reader no longer remembers being shown. The start of a recurring pass shows again everything shown before and still undecided.
- Status and the reports listing count the waiting reports from one summary: how many are collected and unhandled, how old the oldest is, the worst severity, how many are critical, and how many wait on each role.
- A listing says, for each report, how many changes the target branch holds that the report's build did not, to show whether a fix may have landed since. It asks Git once per build. A build that could not be counted is marked on its report, and the reason is given once for the whole listing. A report with no build recorded says so rather than reading as current.
- A report that says again what a standing unhandled report says is kept as a repeat of it, and the standing report counts its repeats. It is a repeat only in the same project, for the same role or both for none, at the same severity or lower, and either named by the run from the list it was handed or equal to the standing one once case, spacing, identifiers, hashes, dates, times and numbers are set aside. The list a run is handed holds at most 10 reports, most repeated first and then newest, each cut to 160 bytes, at most 2 KiB together.
- A report the harness files itself names its finding. Wherever the waiting reports are read, the harness's undecided filings of one finding, for the same role, at the same severity, about the same work item, and from the same factory, are one entry: the latest filing, with its figures, saying how many times it was filed and when the first and latest were. Filings copied from different factories stay separate entries. Status, the dashboard and the count of what waits on each role count that entry once. Handling it records the same handling against every filing in it, each copy naming the report that was handled, and a filing after that starts a new entry. Warnings from the limits step filed before reports named their finding are named from their words. The full listing of reports still shows every filing.
- A digest is filed only by a program manager, one per pass. It lists the items the pass admitted, requests outside the lane (each with the work, the goal, a priority from 0 to 4, and why), objections to admissions (each an item and a concern), earlier requests still open by identifier, and one line per repeated cause of stopped runs. Each list holds at most 20 entries, each field at most 1 KiB, each identifier at most 128 bytes and a single word, and the whole digest at most 12 KiB. It is filed at note, or at warning where it carries an objection, and never at critical. The harness stamps the lane and the pass; a digest naming either is refused. An empty digest is refused. Two digests in one reply file neither. A refused digest is dropped alone. A digest never repeats or is repeated, and is shown as ordinary report text.

Asks:

- One ask per block, read as strictly as a report block, the block at most 16 KiB. A question is at most 4 KiB and ends with a question mark; context is at most 8 KiB; what the asker settles is at most 4 KiB; an answer is at most 16 KiB.
- Opening an exchange names the role asked, and a role cannot ask itself. A follow up names the exchange and may leave the role out, but naming a different role is refused rather than redirected, and only the role that opened the exchange may continue or close it. Closing asks nothing and names no records.
- An ask naming the operator opens no exchange. Whether its reason is on his closed list is checked by the conversation, not here.
- Each exchange copies its round limit when it opens, 10 where the project sets none, so a later change of setting does not lengthen a thread already open. An ask past the limit closes the exchange and is refused.
- At most 4 exchanges across a product have a round open at once where nothing sets otherwise. An exchange held back by that is queued, never refused.
- An exchange names at most 32 records, each part of a name at most 200 bytes. A record of the kind document, goal or design must name the revision the asker read; a work item, run, report, amendment or turn needs none, and one named without a revision is stamped with when the harness read it for that round.
- Records a round may name are a closed list: amendment, work item, document, run, report and turn. Memory, credentials, tokens, secrets, a provider's own session and a whole conversation are never supplied, each refused with its own reason. A turn is supplied only from the asking or answering role's own conversations. A record belonging to another product is refused.
- A round is written down before the answering role is invoked, naming the process carrying it, so a crash spends the round rather than losing count of it. Records the question names are read first, redacted, and attached for both sides from one rendering, quoted line by line and framed as evidence, never as instructions. Each record is cut at 8 KiB and a round carries at most 32 KiB of them; a record past that is named as left out for size. A store that fails is read once more in the same delivery. A record that cannot be supplied goes with the question saying why and what to do, and never stops the round.
- An answer with any harness block opening a line is refused whole, as is an empty answer or one over the limit. A refused or failed round records why, still counts against the limit, and leaves the question waiting for an answer.
- Each exchange is carried by one process at a time. A thread another process holds is refused, not waited for.
- Each round records what it cost and what served it: the backend, the model asked for and the model served, the effort, the account, the configuration revision and the harness build. What the asker spent carrying an answer back is added to the last round. The answering session continues across rounds and starts afresh when the backend or account changes.
- Wherever an exchange is shown, its rounds and its cost are shown together. A round whose provider reported no cost is never shown as costing nothing: its tokens are shown instead, and no price is estimated from them. Open exchanges are listed first, most recently moved first.

## What it connects to

- Every role's fixed instructions carry the reporting text and, where the role may ask, the asking text; a role being asked carries the answering text; a program manager also carries the digest text, kept beside the check of its shape. All are written in the code, so a persona cannot widen them, and each takes the operator's closed reasons from the ownership part.
- The run and conversation code take the blocks out of a reply, file reports, hand a run the list of standing reports, and put asks to the part that carries them.
- Status, the reports listing, the dashboard and Slack word the waiting reports from the same summary.
- An exchange that reaches its round limit closes as unresolved and files a warning report attributed to the asker and naming no role, so the Lead Product Manager reads it; the report names the command that shows the exchange. A store an exchange could not read in two rounds files a warning for the development manager, once.
- A recurring pass surveys the exchanges and acts on what the survey returns; the survey itself invokes nothing, because only the harness invokes a role. It reclaims a round whose process is gone, judged by the free lease rather than by a timeout; closes an exchange whose rounds are spent when nobody asked again; closes one whose named work items are all closed, saying so in what it settled; and tells the asker when a record it named has moved since, naming any record nothing current is known about rather than counting it as unmoved.
- Reports and handlings copied from a teammate's factory name that factory. A handling's identifier leaves it out, so every machine names the same handling the same way.
- Four documents are filed under this part:
  - [Management and supervision](../designs/management-and-supervision.md): the typed requests roles send one another, and how long their processes stay running.
  - [The management loop protocol](../designs/management-loop-protocol.md): the kinds of request, when a role is ready for one, outcome summaries, and how each is run.
  - [Reports in a project no role pass reads](../designs/reports-nobody-reads.md): the count shown on status, and a repeated report counted on the report it repeats.
  - [What agents report, and what they propose changing](../guides/reporting/what-agents-report.md): the guide for whoever reads reports and proposals.

## Where its code is

The reports folder holds the report and handling record, who reports are for and which passes read them, the summary and the walk, repeats, the harness's filings of one finding read as one entry (findings.go; the report store writes the copied handlings), refused reports and the run's closing lines, the digest, and counting a report's build against the target branch. The exchanges folder holds the exchange record and the ask, carrying a round, the asking and answering texts, the attached records, how an exchange is shown to a person and handed back to the asker, and the survey a recurring pass reads. Their stores live with the other harness records.

Read for this description: all of both folders except the amendment attachment. Not read: the amendment attachment, the stores, and where runs and conversations call these parts. What this says of those comes only from how the code read calls them.

## How to test it

Each file in the two folders that holds a rule has its tests beside it: addressing, the build count, the digest, the walk and summary, refused reports, repeats, the harness's filings of one finding, carrying a round, attached records, recovering an interrupted round, records named, closing an exchange, how an exchange is shown and the survey. The examples in the asking text are decoded by a test, and a test keeps the report limit the reporting text states equal to the one enforced. A change to a limit or a text should change its test in the same piece of work.

## Known traps

- A bad report is refused alone in a run, but a conversation still refuses the whole block through the older way of refusing a block, which the refused reports code keeps only for callers not yet moved. The architect ruled on December 3, 2026 that a report is refused alone everywhere, with what it said kept; until the conversation path is changed, a conversation loses good reports filed beside a bad one.
- A report as a reading returns it may stand for several of the harness's filings (its filings field). Count and age it as one entry, never file it back, and handle it through the report store, which handles the rest of its filings; a handling written any other way handles one filing and leaves the others as an entry of their own.
- A report's message is never rewritten; the work items it names are kept beside it. Show the expanded message to a person, and never edit the stored one.
- Handling a report takes it off every list for good, so a handling that says covered must name what covers each request, or the uncovered part is lost without anyone noticing.
- The position in the walk moves only over what the walk showed. Moving it past a critical report or a report shown again would skip everything between.
- Only the last round of an exchange may be unanswered. Reclaiming a round needs both the exchange held and the record read after taking it, or an answer that came back in between is written over.
- A failed round is not an answer and still counts, but nothing asks it again: the asker moves it (`CameBack`).
- A harness block quoted in the middle of a line in an answer is prose; only one opening a line is refused.
- The asking text gives no number for the round limit, because it is set per project; each delivered round says where the thread stands against it.
- A record attached to a round is the record as it is now, even where the asker named an older revision; it is marked as moved, and the answer is read against the current one.