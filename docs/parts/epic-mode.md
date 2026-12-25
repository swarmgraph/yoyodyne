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
checked_at: 9cdf73163738813baadc3b5511482a1f0225f9d1
parent: overview
status: active
revision: 6
changed:
    action: amended
    by: architect
    at: 2026-12-22T18:49:02.456816Z
    reason: 'Approved amendment f6c1d516 from the build of configured intake reading in epic mode (yoyodyne-ifd.435.110): rule 7 no longer says outside messages are never read, and states rule 10 of the epic mode design instead. Held until that item closes so the part never runs ahead of main.'
approved:
    policy: approvals.designs
    revision: 6
    by: harness
    at: 2026-12-22T18:49:02.456816Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6613, for document-6613.1 under the automatic approval policy
---
# Epic mode and how the harness keeps to the epics the operator named

Part of: overview

## What the part does

The operator can name epics and turn epic mode on. While it is on, the factory starts work only inside the epics he named and still has open, and every other start is refused with a reason a person can read. This part is the record of what he named, the one answer to whether something may start, and what the harness remembers and pays for while it works inside those epics. The rules it carries out are stated in [the epic mode design](../designs/epic-mode-design.md), piece by piece; this description says how the code does it now.

It is seven folders:

- The record of named epics, `internal/epicscope`: one file in the product's state directory saying whether epic mode is on, each naming of an epic with its description copied whole, its members with their texts copied, the items taken out with the operator's words (an item the harness asked him about that never joined is marked kept out, his answer no), its budget, and when it ended.
- The one decision on whether something may start, `internal/maystart`: it answers may, may not, or could not tell, with the reason and what would let the same start go ahead.
- What is remembered of each naming, `internal/epicprogress`: the pieces that joined it, the pieces judged and how, the review comments acted on, the checks of the whole epic, its delivery, every start and paid call reserved for it, member texts copied late, and items outside it found able to block a member. Beside those entries, not in any one, it keeps each member tied to the item whose landed change delivered it, written by `Tie` in `tie.go` when a close names `delivered_by`.
- The joining judgment, `internal/epicjoin`: a fresh reviewer session judges whether a piece made inside an epic asks only for what the epic's description, or the text of what the piece came from, already asks. An answer of outside or cannot tell goes to the Lead Product Manager as a report, and her handling of that report is the answer.
- The check of the whole epic, `internal/epiccheck`: a reviewer session that did none of the epic's work says, for each thing the description asks, whether it is delivered. What it is given, and how its answer is kept, is described in [checking a whole epic](checking-a-whole-epic.md), the part below this one.
- The pacing of role passes, `internal/epicwake`: while epic mode is on, a pass of the Lead Product Manager, the development manager or the architect is started by an event of an open epic that the role owes a step for, never by the clock. Three passes of the Lead Product Manager start outside those events while an epic is open: one delivering a critical report to her, one for a question the harness filed her about an intake message (`intakeQuestion` in `internal/readmodel/epicwake.go`), and one for an architect's design or ruling that landed naming build pieces, which she is woken to admit (`internal/orchestrator`, `designlandingwake.go`).
- The cost of an epic and its budget, `internal/epiccost`: what each naming has cost in provider reported cost, and whether its limit refuses its next new start.

## Rules that must hold

1. Membership is the recorded list of members and the pieces recorded as joined, and nothing else. It is never worked out from the tracker, so an item moved or added under an epic in the tracker changes nothing, and the epic is never one of its own members.
2. The record of named epics is written only through the operator's acts, which only a command the operator runs may open. A test holds the folder to the list of files that do, and no role and no scheduler is on it.
3. No file means epic mode is off. A file that is there and cannot be read whole is an error, never read as no file, and nothing starts on it. Reads are strict: an unknown field, anything after the record, a schema other than 1, or a record for another product is refused.
4. The decision on whether something may start is the only code that answers that question. It is asked beside the hold on new work, the hold for design and every other check, and a yes from it lifts none of them. Only may starts anything; could not tell is not a yes.
5. The operator's own conversation with a role, and a question one role asks another inside a turn already allowed, always may start, even where the record cannot be read.
6. An item in more than one open epic may not start until the operator ends all but one or takes it out of the others. An epic whose progress cannot be read lets nothing in it start, and other open epics carry on.
7. While epic mode is on, the clock starts no role pass, the architect's pass over items labelled needs-design does not start, no program manager pass starts, and the review of unmet goals does not start. A query in the project's intake configuration is still read on its own schedule, whether or not an epic is open, because only the operator writes that section; where the record of named epics or the progress files cannot be read, the reading is refused with the reason. An item a message admits starts nothing until the operator adds it to an open epic or epic mode ends, and while an epic is open an intake question waiting on the Lead Product Manager starts her pass.
8. A run that publishes a document starts only where the document answers an open epic or a member of one. A write a person's own command asked for is never refused, and the operator's answer letting one write land lifts the refusal for that write alone. A quick check of a document after a landing runs only for a document judged inside an open epic.
9. A budget refuses only new starts: ready work, a run the operator named, and a rerun that was decided. A run already under way finishes its repairs, its review and its landing whatever the epic has spent, and a check of the whole epic that is owed is made past the limit.
10. Cost that cannot be priced is never counted as nothing and never counts toward a limit. It is said beside the figure. A run reserved for two namings is shared equally between them, and a pass woken for several is shared the same way.
11. A member's text is copied when the operator puts it in, and a piece split from it is judged against that copy, so a later edit of the member cannot widen what its pieces may ask. A piece's text, for judging, is its title, description and acceptance criteria only. A piece that joined and was edited since starts no developer until its new text is judged.
12. At most twelve pieces may join one naming, and nothing raises that. A piece the operator took out still counts; an item he added does not.
13. Every paid call is reserved in the epic's progress before it is made, and its identifier is written down before the call. A reservation with no answer kept is looked up before anything is sent again, so a restart never pays twice for one judgment. A result nobody can know is kept as unknown and shown in status.
14. The answer to a check of the whole epic is kept only from a session that did none of the epic's work; [checking a whole epic](checking-a-whole-epic.md) states this rule whole.
15. A report the harness files for a question about scope has its identifier written into the piece first, so a stop between the two writes files the same report once at the next round, never a second.

## What it connects to

- The scheduler, which asks the decision before every start.
- The read model and status, which group work refused as outside the open epics on the Blocked list, show each epic's cost, and work out the events that wake roles.
- The pile of reports, where questions about scope and evidence go to the Lead Product Manager and her handlings are read back.
- The run records and the cost log, which price an epic's runs and paid calls.
- The provider sessions that judge pieces and check the whole epic: fresh, never resumed, allowed to write nothing.
- For the check of the whole epic, the declared checks, the environment results and the path checks, as [checking a whole epic](checking-a-whole-epic.md) lists them.
- The operator's commands: `yoyo epic` with start, end, add, remove, budget, send-back and off.

The part below it: [checking a whole epic](checking-a-whole-epic.md). The design below it: [epic mode](../designs/epic-mode-design.md) (naming epics, the one decision on what starts, what joins, checking the whole epic, cost, when roles run, and managing work as epics). Guides: [working on one epic](../guides/epic-mode/working-on-one-epic.md), [which epics the factory works on](../guides/epic-mode/which-epics-the-factory-works-on.md) (what the factory does while epic mode is on, and where each named epic stands), [choosing what the factory works on](../guides/choosing-what-the-factory-works-on.md).

## Where its code is

In the seven folders named above, with a test file beside each file. This description covers:

- in the record of named epics, the record itself, its strict read, and its rules for epics, members, removals, budgets and endings;
- in the decision, the main decision and each kind of start it judges;
- in the joining judgment, finding what is owed, judging a piece, filing its question about scope, and reading her handling;
- in what is remembered, the shape of an entry, pieces and their judgments, and why a joined piece waits;
- the pacing of passes and the cost and budget, whole. The check of the whole epic is described in its own part, whose list of Go files decides for that folder's files.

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
- **A build piece of a member's design** that the Lead Product Manager admits with `epic_build_piece` is recorded at creation with the commit of the target branch its document was read at (`internal/epicprogress`, `buildpiece.go`), and its judgment is given the document at that commit, not as the branch holds it later (`internal/epicjoin`, `buildpiece.go`). One build piece of one document is admitted once, matched by its name's words whatever the punctuation. Its record's "from" is the member, so it does not join once that member has left the epic. Joining and the operator's question are a finding's, and use the same run identifier, so a build piece that did not join is never judged again either.
- **Failed judging sessions.** One that nothing answered waits thirty minutes before another try, and after six sessions end without answering, the development manager decides. A call the provider refused cost nothing and is not counted as one of those six.
- **Pacing numbers.** An event waits ten minutes so several cost one pass. A pass that did not settle it is followed by another after an hour. After two such passes it moves up to the Lead Product Manager, and after hers to status as a problem, where nothing more starts for it. An item named first for a role's pass wakes that role and goes from it straight to status, naming it. A member a held revision answers waits on the development manager. A pass that recorded a document moved its events forward, so it is not counted, and the next is due ten minutes after it ended.
- **A member a role's conversation carries.** While a piece broken out of it, or an item it or an item it was broken out of depends on, is unfinished, it waits on nobody and wakes no role. Then one with pieces is the Lead Product Manager's to close; any other is its role's (`carriedByConversation` in `internal/readmodel/epicstate.go`).
- **A step answered with a command only the operator can run.** A role records it as a report addressed to no role, with `epic` naming the epic and `epic_command` holding the whole `yoyo epic add` or `yoyo epic remove`; the harness refuses one whose command is neither, names another epic, or still carries a placeholder such as `<text>` (`internal/report`, `epiccommand.go`). Where the latest such report the role owing a member's step filed about the epic, since it was named, names that member, the read model (`internal/readmodel`, `epicaskedofoperator.go`) says the member waits on the operator, quoting the command, when it was asked and the report. The step is then no role's event, so no further pass starts for it and it is not put on status as a problem. It goes back to the role once the Lead Product Manager handles that report, the role files a newer one about the epic not naming the member, or the command's effect shows: an add of a member already inside, or a remove of one already taken out, leaves him nothing to run. A reply that only quotes a command is never read for this.
- **Sending work back** needs a reason of at most 1000 bytes, starts the count of passes again, and is refused whole where the role it would go back to has no conversation a pass could be taken in.
- **The check of the whole epic** has traps of its own, a refused answer and checks stopped by a restart among them; [checking a whole epic](checking-a-whole-epic.md) states them.
- **The events read a kept picture.** Inside the scheduler, the status picture the events are worked out from is kept between pulls and built again after five minutes, a report filed or handled, a run or pass that scheduler started ending, or a change to the named epics; one pull builds it at most once for the events and the check of the whole epic together (`internal/cli/keptstanding.go`).
- **A long event is cut, and says so.** A woken pass lists each event on one line of at most 2 KiB, and a report's message on its event at most 512 bytes. A line that is cut says it was cut and where the whole is kept (`eventSays` in `internal/orchestrator/epicwakes.go`, `reportSays` in `internal/readmodel/epicwake.go`). The whole is under the reports, or under the epic, where what each check of the whole epic found is listed (`epicprogress.ChecksSaid`). For a check that could not tell, that list also carries the evidence the Lead Product Manager named for its correction. It is the only list a role reads that carries it, so a change to it keeps that evidence.
- **The event for a held document** wakes its writer once and never comes back.
- **Skipped lines of the cost log** are said beside the figure where the epic has paid calls priced from that log, because nobody can say which call a skipped line belonged to.