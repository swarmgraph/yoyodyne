---
id: epic-mode
kind: part
title: Epic mode and how the harness keeps to the epics the operator named
supports:
    - design-document-upkeep
covers:
    - internal/epicscope
    - internal/maystart
    - internal/epicprogress
    - internal/epicjoin
    - internal/epiccheck
    - internal/epicwake
    - internal/epiccost
checked_at: 800b0674cdbefab40765a6f4a4aa3b317f48e85f
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-09T01:15:16.699771Z
    reason: Replaces the refused revision document-5764.1, which put the part 617 bytes over the size limit for a part description. The section now links down to all eight documents placed under the part (six designs and two guides), as the document tree design asks of a parent. To fit, the three lines on what the check of the whole epic reads become one, and the command line is shortened; no connection is dropped and nothing else in the part changes.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-09T01:15:16.699771Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5765, for document-5765.1 under the automatic approval policy
---
# Epic mode and how the harness keeps to the epics the operator named

## What the part does

The operator can name epics and turn epic mode on. While it is on, the factory starts work only inside the epics he named and still has open, and every other start is refused with a reason a person can read. This part is the record of what he named, the one answer to whether something may start, and what the harness remembers and pays for while it works inside those epics. The rules it carries out are stated in the second part of the epic mode design, piece by piece; this description says how the code does it now.

It is seven folders:

- The record of named epics, `internal/epicscope`: one file in the product's state directory saying whether epic mode is on, each naming of an epic with its description copied whole, its members with their texts copied, the items taken out with the operator's words (an item the harness asked him about that never joined is marked kept out, his answer no), its budget, and when it ended.
- The one decision on whether something may start, `internal/maystart`: it answers may, may not, or could not tell, with the reason and what would let the same start go ahead.
- What is remembered of each naming, `internal/epicprogress`: the pieces that joined it, the pieces judged and how, the review comments acted on, the checks of the whole epic, its delivery, every start and paid call reserved for it, member texts copied late, and items outside it found able to block a member.
- The joining judgment, `internal/epicjoin`: a fresh reviewer session judges whether a piece made inside an epic asks only for what the epic's description, or the text of what the piece came from, already asks. An answer of outside or cannot tell goes to the Lead Product Manager as a report, and her handling of that report is the answer.
- The check of the whole epic, `internal/epiccheck`: a reviewer session that did none of the epic's work reads the declared checks' results on the commit and says, for each thing the description asks, whether it is delivered. It is also given the latest check and test of each environment that passed where the harness runs the declared checks, in any run of a member, of an item the operator took out of the epic, or of a child either holds, naming the run; taking an item out does not undo a step taken on the machine, so its pass still counts. A step the description reserves for a person that sets up one of those environments, such as installing something for the whole machine, counts as taken on that pass, because the environment's check cannot pass otherwise. A step with no such pass is still reported as not taken, saying what would settle it. A pass under the developer's restrictions is not given, because it says nothing about the machine. An environment's test names the commit it ran on, and where that is not the commit the check reads, the session is told whether the pass stands for it: it does where nothing the test covers differs between the two commits, which is every file listed by the path check that runs the same command as the test, and that list itself. A pass stands only for its own commit where no path check runs the test, or the two commits cannot be compared. So a later landing that leaves the test's files alone does not make the check ask for the test again on the newer commit. Where a run of a member, or of an item the operator took out, passed an environment's test and no such pass stands for the commit read, the harness runs that test itself on that commit before the session, after its install steps, reserved in the epic's progress and charged to it; a failure is given as what the epic lacks.
- The pacing of role passes, `internal/epicwake`: while epic mode is on, a pass of the Lead Product Manager, the development manager or the architect is started by an event of an open epic that the role owes a step for, never by the clock. Two passes of the Lead Product Manager start outside those events while an epic is open: one delivering a critical report to her, and one for an architect's design or ruling that landed naming build pieces, which she is woken to admit (`internal/orchestrator`, `designlandingwake.go`).
- The cost of an epic and its budget, `internal/epiccost`: what each naming has cost in provider reported cost, and whether its limit refuses its next new start.

## Rules that must hold

1. Membership is the recorded list of members and the pieces recorded as joined, and nothing else. It is never worked out from the tracker, so an item moved or added under an epic in the tracker changes nothing, and the epic is never one of its own members.
2. The record of named epics is written only through the operator's acts, which only a command the operator runs may open. A test holds the folder to the list of files that do, and no role and no scheduler is on it.
3. No file means epic mode is off. A file that is there and cannot be read whole is an error, never read as no file, and nothing starts on it. Reads are strict: an unknown field, anything after the record, a schema other than 1, or a record for another product is refused.
4. The decision on whether something may start is the only code that answers that question. It is asked beside the hold on new work, the hold for design and every other check, and a yes from it lifts none of them. Only may starts anything; could not tell is not a yes.
5. The operator's own conversation with a role, and a question one role asks another inside a turn already allowed, always may start, even where the record cannot be read.
6. An item in more than one open epic may not start until the operator ends all but one or takes it out of the others. An epic whose progress cannot be read lets nothing in it start, and other open epics carry on.
7. While epic mode is on, the clock starts no role pass, the architect's pass over items labelled needs-design does not start, no program manager pass starts, the review of unmet goals does not start, and outside messages are not read for work.
8. A run that publishes a document starts only where the document answers an open epic or a member of one. A write a person's own command asked for is never refused, and the operator's answer letting one write land lifts the refusal for that write alone. A quick check of a document after a landing runs only for a document judged inside an open epic.
9. A budget refuses only new starts: ready work, a run the operator named, and a rerun that was decided. A run already under way finishes its repairs, its review and its landing whatever the epic has spent, and a check of the whole epic that is owed is made past the limit.
10. Cost that cannot be priced is never counted as nothing and never counts toward a limit. It is said beside the figure. A run reserved for two namings is shared equally between them, and a pass woken for several is shared the same way.
11. A member's text is copied when the operator puts it in, and a piece split from it is judged against that copy, so a later edit of the member cannot widen what its pieces may ask. A piece's text, for judging, is its title, description and acceptance criteria only. A piece that joined and was edited since starts no developer until its new text is judged.
12. At most twelve pieces may join one naming, and nothing raises that. A piece the operator took out still counts; an item he added does not.
13. Every paid call is reserved in the epic's progress before it is made, and its identifier is written down before the call. A reservation with no answer kept is looked up before anything is sent again, so a restart never pays twice for one judgment. A result nobody can know is kept as unknown and shown in status.
14. The answer to a check of the whole epic is kept only where the session that gave it wrote, reviewed or judged none of the epic's work. Any other answer is refused and nothing of it is kept.
15. A report the harness files for a question about scope has its identifier written into the piece first, so a stop between the two writes files the same report once at the next round, never a second.

## What it connects to

- The scheduler, which asks the decision before every start.
- The read model and status, which group work refused as outside the open epics on the Blocked list, show each epic's cost, and work out the events that wake roles.
- The pile of reports, where questions about scope and evidence go to the Lead Product Manager and her handlings are read back.
- The run records and the cost log, which price an epic's runs and paid calls.
- The provider sessions that judge pieces and check the whole epic: fresh, never resumed, allowed to write nothing.
- For the check of the whole epic: the declared checks, taken from merge queue candidates or the scheduled check of the target branch, or run on the commit, and an environment's install steps and test (`internal/maincheck`, `environment.go`); the environment results each run recorded (`internal/runstate`, `environment.go`); and the path checks' lists (`internal/checks`) with Git in the primary checkout, which say whether a pass on one commit stands for another.
- The operator's commands: `yoyo epic` with start, end, add, remove, budget, send-back and off.

The designs below it: [the first part](../designs/epic-mode-first-part.md) (naming, the decision, status), [the second part](../designs/epic-mode-second-part.md) (progress, cost, pacing), [joining](../designs/epic-mode-joining.md), [the check of the whole epic](../designs/epic-mode-whole-check.md), [naming again](../designs/naming-an-epic-again.md) and [managing work as epics](../designs/managing-work-as-epics.md). Guides: [working on one epic](../guides/epic-mode/working-on-one-epic.md), [choosing what the factory works on](../guides/choosing-what-the-factory-works-on.md).

## Where its code is

In the seven folders named above, with a test file beside each file. This description covers:

- in the record of named epics, the record itself, its strict read, and its rules for epics, members, removals, budgets and endings;
- in the decision, the main decision and each kind of start it judges;
- in the joining judgment, finding what is owed, judging a piece, filing its question about scope, and reading her handling;
- in what is remembered, the shape of an entry, pieces and their judgments, and why a joined piece waits;
- the pacing of passes, the cost and budget, and the check of the whole epic, whole.

The same folders hold code this description does not yet cover: the operator's acts that write the record and his answers about held documents; the stores that write the progress and wake files; the judgment of review comments; the questions about evidence, findings and items that could block a member; results nobody can know and the operator's own question; how a check gathers the declared checks' results; and the decision's files on held documents, what counts as inside, the list of paths work starts by, and the record of refused starts. A developer changing any of those reads the code first, and adds what it does here in the same change.

## How to test it

Run the project's Go tests for the seven folders. The records are plain files under a state root, so a test makes a state root of its own and writes the records it needs. A change to the decision needs a case for each kind of start, with epic mode off, on with the item inside, on with it outside, and on with a record that cannot be read. A change to judging or checking needs a case where the process stops between reserving a call and keeping its answer.

## Known traps

- **Mode is written out in full.** An absent flag would read as epic mode off and start everything, so a record without its mode is refused rather than read as off.
- **Only the name's own absence is no file.** Opening a link that points at nothing also says not found, so the record is looked for without following links, and anything that is not a regular file is an error.
- **The tracker keeps whole seconds.** A piece counts as split from a member only if it was made after the member entered the epic, and that time is cut to the second before comparing.
- **Work before progress was kept.** Progress has been kept since November 27, 2026. An epic named before then may have had work done that nothing here remembers, and its entry says so.
- **A judgment made without the source text.** A piece judged outside or cannot tell before the text of what it came from was given, with no handling of its question, is judged once more with that text, and only once.
- **A finding that did not join** is never judged again. Its only remaining step is the one question the harness puts to the operator.
- **Failed judging sessions.** One that nothing answered waits thirty minutes before another try, and after six sessions end without answering, the development manager decides. A call the provider refused cost nothing and is not counted as one of those six.
- **Pacing numbers.** An event waits ten minutes so several cost one pass. A pass that did not settle it is followed by another after an hour. After two such passes it moves up to the Lead Product Manager, and after hers to status as a problem, where nothing more starts for it. An item named first for a role's pass wakes that role and goes from it straight to status, naming it. A member a held revision answers waits on the development manager. A pass that recorded a document moved its events forward, so it is not counted, and the next is due ten minutes after it ended.
- **A member a role's conversation carries.** While a piece broken out of it, or an item it or an item it was broken out of depends on, is unfinished, it waits on nobody and wakes no role. Then one with pieces is the Lead Product Manager's to close; any other is its role's (`carriedByConversation` in `internal/readmodel/epicstate.go`).
- **A step answered with a command only the operator can run.** Where a role's reply to a pass started for a member's step quotes `yoyo epic add` or `yoyo epic remove` naming that member and its epic, the read model (`internal/readmodel`, `epicaskedofoperator.go`) says the member waits on the operator, quoting the command and when it was asked. The step is then no role's event, so no further pass starts for it and it is not put on status as a problem. Only replies in that role's conversations between a pass's start and end are read, and a command still carrying a placeholder such as `<text>` is not an answer. A step the role has not answered this way stays with the role.
- **Sending work back** needs a reason of at most 1000 bytes, starts the count of passes again, and is refused whole where the role it would go back to has no conversation a pass could be taken in.
- **A refused answer to the check of the whole epic** is kept as the call's result, marked as one whose result cannot be known and saying why it was refused, so the check is not started again under a new identifier with the same inputs. It goes to the development manager as any such result does, and is made once more under the same identifier when she handles the report. An answer of taken out may begin with the item's identifier and go on with its title; only the identifier is kept, and it must match an item taken out whole.
- **Checks stopped by a restart are not a result.** The project's checks, and an environment's test, run for the check of the whole epic run inside the long-running harness process, so when it stops or restarts, such as to move onto a new build, it stops them part way, and a check cut short reads as failed with exit code -1, naming no failing test. Where the work making the check was stopped, nothing is kept under the checks' reservation, no session is asked, and the check stays under way, so the restarted harness runs the checks again on the same commit (`internal/epiccheck`, `ErrChecksStopped`). A check stopped for any other reason, such as reaching its time limit or printing nothing for too long, is a result, and its line says what stopped it (`internal/maincheck`, `endedNamingNoTest`).
- **The event for a held document** wakes its writer once and never comes back.
- **Skipped lines of the cost log** are said beside the figure where the epic has paid calls priced from that log, because nobody can say which call a skipped line belonged to.