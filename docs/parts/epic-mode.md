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
checked_at: 943128e4fbea3565b21e3edfe95fde5d3f9ce11f
parent: overview
passages:
    - id: p9.1
      at: rules-that-must-hold/1
      words: Membership is the recorded list of members and
      changed: 9
    - id: p9.2
      at: rules-that-must-hold/2
      words: The record of named epics is written only
      changed: 11
    - id: p9.3
      at: rules-that-must-hold/3
      words: No file means epic mode is off. A
      changed: 9
    - id: p9.4
      at: rules-that-must-hold/4
      words: The decision on whether something may start is
      changed: 9
    - id: p9.5
      at: rules-that-must-hold/5
      words: The operator's own conversation with a role, and
      changed: 9
    - id: p9.6
      at: rules-that-must-hold/6
      words: An item in more than one open epic
      changed: 9
    - id: p9.7
      at: rules-that-must-hold/7
      words: A query in the project's intake configuration is
      changed: 9
    - id: p9.8
      at: rules-that-must-hold/8
      words: A run that publishes a document starts only
      changed: 9
    - id: p9.9
      at: rules-that-must-hold/9
      words: What a budget refuses is stated in the
      changed: 9
    - id: p9.10
      at: rules-that-must-hold/10
      words: How cost that cannot be priced is shown
      changed: 9
    - id: p9.11
      at: rules-that-must-hold/11
      words: A member's text is copied when the operator
      changed: 9
    - id: p9.12
      at: rules-that-must-hold/12
      words: At most twelve pieces may join one naming,
      changed: 10
    - id: p9.13
      at: rules-that-must-hold/13
      words: Every paid call is reserved in the epic's
      changed: 9
    - id: p9.14
      at: rules-that-must-hold/14
      words: The answer to a check of the whole
      changed: 9
    - id: p9.15
      at: rules-that-must-hold/15
      words: A report the harness files for a question
      changed: 9
status: active
revision: 11
changed:
    action: amended
    by: architect
    at: 2026-12-30T05:17:06.645744Z
    reason: 'yoyodyne-8a8zs.17: on December 29, 2026 the operator asked to answer their own decisions where they meet them. Section 1 of the epic mode design already allows three acts from the dashboard under limits; rule 2 of this part still allowed only a command. Rule 2 now says the same as the design, marked as decided and not built. No other rule changes.'
    outcomes:
        - passage: p9.2
          outcome: existing-work
          names: yoyodyne-8a8zs.17
    impact:
        passages:
            - passage: p9.2
              answers:
                - item: yoyodyne-8a8zs.17
                  why: 'It gains what it waits for: this item builds the acts the rule now allows, and its text asks for nothing the rule still refuses.'
                - item: yoyodyne-l9py6
                  why: It builds answers to document approvals, proposed changes and a role's question. None of those writes the record of named epics.
                - item: yoyodyne-56z8w
                  why: Its ruling moves the choice of what joins an epic from a reviewer to the role that makes the piece, which is kept in the epic's progress. It keeps adding members as the operator's act alone, and this change does too.
                - item: yoyodyne-k6p43
                  why: This epic's members and criteria are unchanged. The operator still decides what is added to it, kept out of it or spent on it, and only gains a second place to do so.
                - item: yoyodyne-ifd.435.57
                  why: The trial reads one configured query and records how each message ended. An item a message admits still starts nothing until the operator adds it to an open epic.
                - item: yoyodyne-ifd.433.44.1
                  why: It adds a list of labels to the configuration and neither reads nor writes the record of named epics.
                - item: yoyodyne-ue11m
                  why: It rewords one warning about the size of the shipped documentation and does not touch epics.
                - item: yoyodyne-3wiii
                  why: It brings the documents on landing, ordering and releases up to date. None of them loses anything it relies on by this rule, which only adds a way in for the operator.
                - item: yoyodyne-l6y23
                  why: It brings the documents about documents and their upkeep up to date, and who may write the record of named epics is not among what they state.
                - item: yoyodyne-wk3ma.3
                  why: It revises documents listed as contradicting another. This change removes one such difference, between this rule and section 1 of the epic mode design.
        follows:
            - When the acts are built, the test that holds the record to its list of writers gains the one file that carries them, and this rule stops calling them not built.
            - Roles, the scheduler and the shared dashboard token still have no way to write the record. Naming an epic, ending one and turning epic mode on or off stay at the command line.
approved:
    policy: approvals.designs
    revision: 11
    by: harness
    at: 2026-12-30T05:17:06.645744Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 7, for document-7.1 under the automatic approval policy
---
# Epic mode and how the harness keeps to the epics the operator named

Part of: overview

## What the part does

The operator can name epics and turn epic mode on. While it is on, the factory starts work only inside the epics he named and still has open, and every other start is refused with a reason a person can read. This part is the record of what he named, the one answer to whether something may start, and what the harness remembers while it works inside those epics. The rules it carries out are stated in [the epic mode design](../designs/epic-mode-design.md), piece by piece; this description says how the code does it now.

It describes five folders itself:

- The record of named epics, `internal/epicscope`: one file in the product's state directory saying whether epic mode is on, each naming of an epic with its description copied whole, its members with their texts copied, the items taken out with the operator's words (an item the harness asked him about that never joined is marked kept out, his answer no), its budget, and when it ended.
- The one decision on whether something may start, `internal/maystart`: it answers may, may not, or could not tell, with the reason and what would let the same start go ahead.
- What is remembered of each naming, `internal/epicprogress`: the pieces that joined it, the pieces judged and how, the review comments acted on, the checks of the whole epic, its delivery, every start and paid call reserved for it, member texts copied late, and items outside it found able to block a member. `DecidePiece` in `decide.go` records a role's decision, in or out, with its conversation, turn and reason, as a piece is made, edited (`Edit`) or decided later; it stands over any judgment, and a piece stopped keeps its place in the count but is no item of the epic (`LeftOut`). Beside those entries, not in any one, it keeps each member tied to the item whose landed change delivered it, written by `Tie` in `tie.go` when a close names `delivered_by`, and each member closed as work that changes no file, written by `CloseNoFile` in `nofile.go` when a close gives `changes_no_file`.
- The joining judgment, `internal/epicjoin`: a fresh reviewer session judges whether a piece no role decided asks only for what the epic's description, or the text of what it came from, already asks. It judges no edit of a piece that joined: that waits for the Lead Product Manager. An answer of outside or cannot tell goes to the Lead Product Manager as a report, and her handling of that report is the answer. Until a piece's judgment is made, the harness files no question about it as an outside item that could block a member; a piece that did not join may be asked about that way too.
- The check of the whole epic, `internal/epiccheck`: a reviewer session that did none of the epic's work says, for each thing the description asks, whether it is delivered. What it is given, and how its answer is kept, is described in [checking a whole epic](checking-a-whole-epic.md), a part below this one.

Two more folders, `internal/epicwake` (what starts a role's pass while epic mode is on) and `internal/epiccost` (what each named epic has cost against its budget), are described in [when a role's pass starts, and what an epic costs](epic-mode-pacing-and-cost.md), a part below this one.

## Rules that must hold

1. Membership is the recorded list of members and the pieces recorded as joined, and nothing else. It is never worked out from the tracker, so an item moved or added under an epic in the tracker changes nothing, and the epic is never one of its own members.
2. The record of named epics is written only through the operator's acts, which only a command the operator runs may open. A test holds the folder to the list of files that do, and no role and no scheduler is on it. One other way in is decided and not built: the operator's own act on the dashboard, which may add an item to an open epic, keep one out, or set an epic's budget, and nothing else. It is taken only for a request carrying a person's own dashboard token, where that person holds the grant to own intent, and it goes through the same functions as the commands. Its limits are in section 1 of [the design](../designs/epic-mode-design.md).
3. No file means epic mode is off. A file that is there and cannot be read whole is an error, never read as no file, and nothing starts on it. Reads are strict: an unknown field, anything after the record, a schema other than 1, or a record for another product is refused.
4. The decision on whether something may start is the only code that answers that question. It is asked beside the hold on new work, the hold for design and every other check, and a yes from it lifts none of them. Only may starts anything; could not tell is not a yes.
5. The operator's own conversation with a role, and a question one role asks another inside a turn already allowed, always may start, even where the record cannot be read.
6. An item in more than one open epic may not start until the operator ends all but one or takes it out of the others. An epic whose progress cannot be read lets nothing in it start, and other open epics carry on.
7. A query in the project's intake configuration is still read on its own schedule, whether or not an epic is open, because only the operator writes that section; where the record of named epics or the progress files cannot be read, the reading is refused with the reason. An item a message admits starts nothing until the operator adds it to an open epic or epic mode ends. Which role passes start while epic mode is on is stated in [the part below this one](epic-mode-pacing-and-cost.md), rule 1.
8. A run that publishes a document starts only where the document answers an open epic or a member of one, or covers code a member touches. A write a person's own command asked for is never refused, and the operator's answer letting one write land lifts the refusal for that write alone. A run publishing a revision that only adds links down to the document's children, each asked for by an open follow-up its owner owns, may start too (`ForChildLinks`; [the design](../designs/missing-child-links-reach-their-owner.md), decision 4). A quick check of a document after a landing runs for every document that covers the landed code, inside the open epics or outside them, wherever the record of named epics can be read (`CheckOfADocument`). While epic mode is on, what that check finds untrue is rewritten only for a document inside an open epic: one that answers an open epic or a member of one, or covers code a member touches (`DocumentWritingOf`). Any other document is not rewritten and stays listed with what its check found.
9. What a budget refuses is stated in [the part below this one](epic-mode-pacing-and-cost.md), rule 2.
10. How cost that cannot be priced is shown and shared is stated in [the part below this one](epic-mode-pacing-and-cost.md), rule 3.
11. A member's text is copied when the operator puts it in, and a piece split from it is judged against that copy, so a later edit of the member cannot widen what its pieces may ask. A piece's text, for judging, is its title, description and acceptance criteria only. A piece that joined and was edited since starts no developer until its new text is judged.
12. At most twelve pieces may join one naming, or twice the members the operator has in it now, whichever is larger. Only his own acts change that number: a piece that joined is not a member, and no setting raises it. A piece the operator took out still counts; an item he added does not. Where the number falls below what has joined, those pieces stay. The decision is [how many pieces may join an epic](../decisions/how-many-pieces-may-join-an-epic.md).
13. Every paid call is reserved in the epic's progress before it is made, and its identifier is written down before the call. A reservation with no answer kept is looked up before anything is sent again, so a restart never pays twice for one judgment. A result nobody can know is kept as unknown and shown in status.
14. The answer to a check of the whole epic is kept only from a session that did none of the epic's work; [checking a whole epic](checking-a-whole-epic.md) states this rule whole.
15. A report the harness files for a question about scope has its identifier written into the piece first, so a stop between the two writes files the same report once at the next round, never a second.

## What it connects to

- The scheduler, which asks the decision before every start.
- The read model and status, which group work refused as outside the open epics on the Blocked list.
- The pile of reports, where questions about scope and evidence go to the Lead Product Manager and her handlings are read back.
- The provider sessions that judge pieces and check the whole epic: fresh, never resumed, allowed to write nothing.
- For the check of the whole epic, the declared checks, the environment results and the path checks, as [checking a whole epic](checking-a-whole-epic.md) lists them.
- The operator's commands: `yoyo epic` with start, end, add, remove, budget, send-back and off.

The parts below it: [checking a whole epic](checking-a-whole-epic.md); [when a role's pass starts, and what an epic costs](epic-mode-pacing-and-cost.md) (the pacing of role passes while epic mode is on, sending work back, and each epic's cost against its budget). The design below it: [epic mode](../designs/epic-mode-design.md) (naming epics, the one decision on what starts, what joins, checking the whole epic, cost, when roles run, and managing work as epics). Guides: [working on one epic](../guides/epic-mode/working-on-one-epic.md), [which epics the factory works on](../guides/epic-mode/which-epics-the-factory-works-on.md) (what the factory does while epic mode is on, and where each named epic stands), [choosing what the factory works on](../guides/choosing-what-the-factory-works-on.md).

## Where its code is

In the five folders named above, with a test file beside each file. This description covers:

- in the record of named epics, the record itself, its strict read, and its rules for epics, members, removals, budgets and endings;
- in the decision, the main decision and each kind of start it judges;
- in the joining judgment, finding what is owed, judging a piece, filing its question about scope, and reading her handling;
- in what is remembered, the shape of an entry, pieces and their judgments, and why a joined piece waits.

The check of the whole epic, the pacing of passes, and the cost and budget are each described in their own part below this one, whose list of Go files decides for that folder's files.

The same folders hold code this description does not yet cover: the operator's acts that write the record and his answers about held documents; the stores that write the progress files; the judgment of review comments; the questions about evidence, findings and items that could block a member; results nobody can know and the operator's own question; how a check gathers the declared checks' results; and the decision's files on held documents, what counts as inside, the list of paths work starts by, and the record of refused starts. A developer changing any of those reads the code first, and adds what it does here in the same change.

## How to test it

Run the project's Go tests for the five folders. The records are plain files under a state root, so a test makes a state root of its own and writes the records it needs. A change to the decision needs a case for each kind of start, with epic mode off, on with the item inside, on with it outside, and on with a record that cannot be read. A change to judging or checking needs a case where the process stops between reserving a call and keeping its answer.

## Known traps

- **Mode is written out in full.** An absent flag would read as epic mode off and start everything, so a record without its mode is refused rather than read as off.
- **Only the name's own absence is no file.** Opening a link that points at nothing also says not found, so the record is looked for without following links, and anything that is not a regular file is an error.
- **The tracker keeps whole seconds.** A piece counts as split from a member only if it was made after the member entered the epic, and that time is cut to the second before comparing.
- **The progress files are shared by builds.** They are read and saved through `internal/recordjson`: a read that only decides steps over a field a newer build added, and every save writes it back where it was, matched inside a list by the element's `RecordKey`. An element type added to the record without a `RecordKey` is matched by position only while its list keeps its length, so a save that appends to it refuses where a newer build's field would be lost. A `record_version` above the one `progressKind` names is refused; a field whose absence would make an older build do wrong raises it (the decision [records-shared-across-builds](../decisions/records-shared-across-builds.md), rule 4).
- **Work before progress was kept.** Progress has been kept since November 27, 2026. An epic named before then may have had work done that nothing here remembers, and its entry says so.
- **A judgment made without the source text.** A piece judged outside or cannot tell before the text of what it came from was given, with no handling of its question, is judged once more with that text, and only once.
- **A finding that did not join** is never judged again, unless it was turned away for the limit alone. Its other steps are the one question the harness puts to the operator and a role's decision.
- **The limit on what may join** is worked out at each reading (`MayJoin` in `internal/epicprogress/epicprogress.go`): twelve, or twice the members in the operator's record of the naming, whichever is larger. A piece turned away for it alone is judged once there is room, oldest first, under a new reservation (`HasRoomAgain`, `JudgeForRoom`). The reason kept with a piece turned away holds the numbers of that moment, so status uses `View.WhyNotJoined`, which works them out again.
- **A build piece of a member's design** (`epic_build_piece`) is recorded with the target branch commit its document was read at, and judged on the document at that commit (`buildpiece.go` in `internal/epicprogress` and `internal/epicjoin`). One build piece of one document is admitted once. Its "from" is the member, and its question to the operator is a finding's.
- **A start for no open epic is recorded on its run.** A run epic mode does not hold though it is for no open epic (`State.LetThroughEpicMode` in `internal/runstate`: the weekly header landing, a person's own document command, a revision that only adds child links; and a write the operator let land) starts with nothing written into any epic's progress. `ReserveRunOf` answers it as `Outside`, and the run's record says `outside_epics`. A new kind of start let through belongs in that function too, or the reservation refuses what the decision allowed.
- **Failed judging sessions.** One that nothing answered waits thirty minutes before another try, and after six sessions end without answering, the development manager decides. A call the provider refused cost nothing and is not counted as one of those six.
- **What each check of the whole epic found** is listed under the epic (`epicprogress.ChecksSaid`), and that is where a woken pass's cut event line points. For a check that could not tell, that list also carries the evidence the Lead Product Manager named for its correction. It is the only list a role reads that carries it, so a change to it keeps that evidence.
- **The check of the whole epic** has traps of its own, a refused answer and checks stopped by a restart among them; [checking a whole epic](checking-a-whole-epic.md) states them.
- **Pacing and cost** have traps of their own, the pacing numbers and the operator's command step among them; [the part below this one](epic-mode-pacing-and-cost.md) states them.