---
id: ownership-and-the-operator
kind: design
title: Who owns what, and when it reaches the operator
supports:
    - v1-goals
covers:
    - internal/ownership
    - internal/readmodel/operatoraction.go
    - internal/readmodel/amendments.go
    - internal/runstate/amendment.go
    - internal/chat/amendmentdecision.go
checked_at: a588e79669e992e6a21e2f94eadccac5a7d480ad
status: active
revisions:
    - action: created
      by: architect
      at: 2026-09-30T02:00:00Z
      reason: 'yoyodyne-ifd.430 - Mason''s direction of 2026-09-29: one ownership registry and one resolver every surface reads, a closed list of what is the operator''s held by a test, an escalation ladder between roles, and missing capabilities recorded as defects rather than asks of the operator'
    - action: amended
      by: architect
      at: 2026-10-21T02:49:08.793992Z
      reason: yoyodyne-ifd.437.14 - the owning role decides a proposed change to its own documents with the amendment action and reports afterwards; the operator decides only a goals or brief change that alters intent or does not say, and may override. Also folds in approved amendment-93e36b92 (the closed list under the names the code uses, and the escalated brake hold going to the Lead Product Manager with the operator told) and approved amendment-7f69c6ac (owners for the brake hold, a stalled queue, a provider's usage limit, and the harness's pause for capacity). The table keeps the entry kind 'usage window' as main writes it, because the terms register still names it for this document.
    - action: amended
      by: architect
      at: 2026-10-22T07:15:18.422149Z
      reason: 'Approved amendment-5fe0aad5: the table gains a row for a document waiting on approval, which the registry now has a rule for. A brief, goals, non-goals or operating rules document is the operator''s for fundamental intent; any other stays its owning role''s and carries hand while its approval policy needs him. The kind joins the list of kinds. Nothing else changes; ''usage window'' stays as main writes it because the terms register still names it for this document.'
    - action: amended
      by: architect
      at: 2026-10-22T14:53:28.714302Z
      reason: 'Replacing the coined vocabulary in the governed documents, first document (part of yoyodyne-ifd.437.21): the table''s entry kind for a provider''s usage limit is now written in the register''s ordinary words, since the terms-check fix (yoyodyne-ifd.437.48) lets a document drop a retired term its register row names. Nothing else changes.'
    - action: amended
      by: architect
      at: 2026-10-22T23:20:08.098546Z
      reason: 'Approved amendment-d1664063: the section names every case the registry carries the operator''s hand for (the two it named, the development manager''s raise past her own five, and a proposed change whose owning role cannot decide it), says a hand with no closing item is shown as a missing capability, and says which two roles may record a hand and only for a missing capability. Nothing else changes.'
    - action: amended
      by: architect
      at: 2026-10-23T00:50:09.273218Z
      reason: 'yoyodyne-ifd.432.25.12: the hand case for raising an item''s limit past the development manager''s own five now says the Lead Product Manager decides it, up to five more, with no raise past ten, matching the stopped-run recovery ruling on main at 788f6ce5. Answers the reviewer''s report-46aa3d00 that the two designs disagreed. Nothing else changes.'
    - action: amended
      by: architect
      at: 2026-10-23T10:45:03.369948Z
      reason: 'Answers the reviewer''s report-d208cf81: the report row now says that a handling recorded before such handlings were refused, which names the operator without a reason from the closed list, goes back to the role that recorded it, as the fix for old report handlings (yoyodyne-ifd.432.25.9) does. Nothing else changes.'
    - action: amended
      by: architect
      at: 2026-10-24T21:37:13.812547Z
      reason: 'Part of the follow-up queue design (yoyodyne-ifd.432.25.20), as its section on designs this changes promises: the entry kind follow-up joins the list of kinds and the table, owned by the owner it recorded and the operator only with a reason from the closed list; an entry that has a follow-up is shown once with one owner; a test holds that; showing a follow-up as a second entry is recorded as rejected. Written against main at 928cbe4d. Nothing else changes.'
    - action: amended
      by: architect
      at: 2026-10-26T18:30:58.491794Z
      reason: 'yoyodyne-ifd.430.69: the section on who decides a proposed change gains what the record of a proposal keeps: the revision and commit it was written against, its withdrawal by the proposer or the operator, and the revision, runs and landed commit that carry an approved change, named by the owner''s typed write rather than found by matching document and time. Answers the developer''s reports e27a1e81, b3af2aa3 and 0b4dde7d. Written against main at 840ed8b3; nothing else in the design changes.'
    - action: amended
      by: architect
      at: 2026-11-07T07:27:34.871541Z
      reason: 'The scheduled message intake design (yoyodyne-ifd.435.41) promises this in its list of documents it changes: the table and the list of kinds gain the intake question, owned as the query says, and the wording of the human-gate and protected-file reasons widens to cover a step a query reserved for a person and a section of the configuration that every role''s write refuses. No reason is added to the closed list. One enforced check and one build note go with it. Written against main at 45a44e76; nothing else changes.'
    - action: amended
      by: architect
      at: 2026-11-19T04:38:32.222791Z
      reason: 'yoyodyne-la2d: the closed list of reasons the operator owns gains `install`, for a program that has to be installed or put on the search path on the harness''s machine. The outage row returns it for a provider program that cannot be found, instead of `credential`. Adding a reason is now a revision of the closed-list section, checked against the invariant''s wording, which already covers an act only a person can physically perform, so the invariant is unchanged. Adds the plain wording for every reason, two tests and three build items. Fixes both contradictions the reviewer found in the refused document-3029.1. Answers report-6e42263e and report-cd0ca6fd. Written against main at e4c9aa75.'
    - action: amended
      by: architect
      at: 2026-11-19T17:04:47.537531Z
      reason: 'Part of replacing the coined vocabulary in the governed documents (yoyodyne-ifd.437.21): the entry kind for a step only a person can take was written with the retired word for a required check, in the list of kinds and in the owner table. Both now read ''a step set aside for a person'', the plain wording this design already gives the reason, with the stored name `human-gate` beside it. Nothing else changes. Written against main at 473d3600.'
    - action: amended
      by: architect
      at: 2026-11-20T16:23:02.313856Z
      reason: 'Approved amendment-645896574114e1e18b036497d9147f0a from the developer on the build letting the Lead Product Manager grant attempts past the development manager''s five (yoyodyne-ifd.432.25.13): that raise leaves the hand cases, which become three, and the section says the harness carries out her grant, tells the operator afterwards, and refuses a raise past ten. Held until that build closes, so the design does not run ahead of the code. Written against main at 84b45228; nothing else in the section changes.'
    - action: amended
      by: architect
      at: 2026-11-21T03:37:12.779943Z
      reason: 'Approved amendment-df79a1a66adf9cb96e3eba21804f854a from the developer on the build of the rule for a watch session left on an older build (yoyodyne-ifd.431.13): the table gains a row for the stale build kind, owned by the harness, the development manager or the Lead Product Manager by case, never the operator. Held until that build closes, so the design does not run ahead of the code. Written against main at 7b178c05; nothing else in the section changes.'
    - action: amended
      by: architect
      at: 2026-11-21T09:30:27.692321Z
      reason: 'Follows the stale build row (revision 13, from the developer''s amendment-df79a1a6 on the build for a watch session left on an older build, yoyodyne-ifd.431.13): the list of kinds names stale build, as the sentence under the table promised. Nothing else in the section changes. The pointer sentence under the table is dropped in the next revision. Written against main at 3387420c.'
    - action: amended
      by: architect
      at: 2026-11-21T11:36:59.86487Z
      reason: 'Follows revision 14, which added stale build to the list of kinds under One registry, one resolver: the sentence under the table promising that addition is now false and is dropped. The table is copied exactly; nothing else in the section changes. Written against main at 485dc5bb.'
    - action: amended
      by: architect
      at: 2026-11-23T13:25:24.148891Z
      reason: 'Answers the reviewer''s report-af1282f0 and the developer''s report-bc97796a on the ownership label build (yoyodyne-75sv): new runs refused because the main checkout holds uncommitted changes were owned by the harness, which can only try again. The stall row now gives them to the Lead Product Manager to classify, as the stale build row already does for a build move stopped the same way. Nothing else in the section changes. Written against main at 5a72871a.'
    - action: amended
      by: architect
      at: 2026-11-23T18:35:44.866625Z
      reason: 'Approved amendment-6dd848b7 and the reviewer''s report-06e848c9: the table gains the concern kind (yoyodyne-o4gg, on main). It also gains fifteen kinds the registry has rules for and the table left out, and the rows for owed steps, publications, stoppages, held work and steps set aside for a person now say what the code does. What is not yet built, and the two sections still to follow, are said under the table. Read from main at 0bbabbeaadf8, and the kinds, empty slot and stale build at f5a6bccc.'
    - action: amended
      by: architect
      at: 2026-11-26T10:46:04.096648Z
      reason: Written whole again from main at 7b966a408cc0, replacing the handed-back revision (document-3851.1). The list of kinds points to the table; the closed list covers a concern and a merge left to a person; five rows say what the code does; two subsections describe the step checks (yoyodyne-r3xa) and what credential means (yoyodyne-e427) from internal/ownership; the reviewer joins the escalation ladder; asks meet the step checks once yoyodyne-ifd.430.101 is built. Links to stopped-run recovery and follow-ups name the files only.
    - action: amended
      by: architect
      at: 2026-12-04T01:52:42.690278Z
      reason: 'yoyodyne-ihd7.8: the design now names the code it describes, checked against main at 16d93ff4: the ownership package, the operator''s waiting list in the read model, and the record, decision and display of proposed changes. The section text is unchanged; only the list of code is added. internal/amendment is left to the decision record on who approves a change to intent, which already names it.'
    - action: amended
      by: architect
      at: 2026-12-05T18:37:55.27981Z
      reason: 'Upkeep: the registry gained the kind epic-step-not-taken (owned by the role the step is with, remedy yoyo epic send-back), and the table, which is the complete list of kinds, had no row for it. One row added; nothing else changes.'
approvals:
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-10-21T02:49:08.793992Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1379, for document-1379.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-10-22T07:15:18.422149Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1473, for document-1473.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-10-22T14:53:28.714302Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1494, for document-1494.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 4
      by: harness
      at: 2026-10-22T23:20:08.098546Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1519, for document-1519.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 5
      by: harness
      at: 2026-10-23T00:50:09.273218Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1524, for document-1524.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 6
      by: harness
      at: 2026-10-23T10:45:03.369948Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1551, for document-1551.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 7
      by: harness
      at: 2026-10-24T21:37:13.812547Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1655, for document-1655.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 8
      by: harness
      at: 2026-10-26T18:30:58.491794Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1807, for document-1807.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 9
      by: harness
      at: 2026-11-07T07:27:34.871541Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2422, for document-2422.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 10
      by: harness
      at: 2026-11-19T04:38:32.222791Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3033, for document-3033.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 11
      by: harness
      at: 2026-11-19T17:04:47.537531Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3110, for document-3110.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 12
      by: harness
      at: 2026-11-20T16:23:02.313856Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3150, for document-3150.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 13
      by: harness
      at: 2026-11-21T03:37:12.779943Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3278, for document-3278.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 14
      by: harness
      at: 2026-11-21T09:30:27.692321Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3310, for document-3310.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 15
      by: harness
      at: 2026-11-21T11:36:59.86487Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3317, for document-3317.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 16
      by: harness
      at: 2026-11-23T13:25:24.148891Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3670, for document-3670.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 17
      by: harness
      at: 2026-11-23T18:35:44.866625Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3725, for document-3725.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 18
      by: harness
      at: 2026-11-26T10:46:04.096648Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4115, for document-4115.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 19
      by: harness
      at: 2026-12-04T01:52:42.690278Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5031, for document-5031.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 20
      by: harness
      at: 2026-12-05T18:37:55.27981Z
      reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 6, for document-6.1 under the automatic approval policy
---
# Who owns what, and when it reaches the operator

Serves the autonomy goal: the operator states intent and approves the brief and
goals, and the roles run the rest. The operator's rule of 2026-09-26 says what
that leaves him: a change to the fundamental goals, meaning one after which the
goals would admit work they refused or refuse work they admitted. Everything
else consistent with the goals is delegated to the Lead Product Manager, or to
a program manager in its lane. This design adds the acts only a person can
physically perform, because no delegation reaches those.

## The problem this ends

Every surface has worked out on its own who moves an entry, and a case its
rules did not cover fell to the operator. The read model's owed step was
hard-coded to the operator under a comment saying it was the harness's. A
program manager's critical report reached him as something only a person could
act on, when the remedy was the development manager's re-run. Escalations of
empty runs on parked items reached him. Each was fixed where it was found, and
new code kept adding places that decide. The fix is to have exactly one place
that decides, and to make the operator an answer that place gives only for a
named reason.

## One registry, one resolver

A new package, `internal/ownership`, holds the registry. It is a table keyed by
entry kind. The kinds are the ones the read model already names, and each has
one row in the table under *The rule for each kind*; that table is the list of
kinds, and no second list is kept. Each kind has one rule. The rule reads the
entry's record and returns:

- `owner`, from the existing mover vocabulary: the operator, a role, the
  harness, or nobody where the entry lifts on a clock no one controls;
- `reason`, required when the owner is the operator and empty otherwise;
- `remedy`, the one act that ends the entry, in the words the surfaces print;
- `capability`, the registered action or tool the remedy needs;
- `hand`, present only when the owner is a role but the harness cannot yet
  perform the remedy for it (below).

The read model calls the resolver once per entry as it builds the standing.
The dashboard, the Slack sink, `yoyo status`, the conversations' context, the
needs-a-human line, the development manager's pass, and report handling all
project the answer the read model carries. None of them derives an owner. This
is the one-read-model invariant applied to who owns what.

**A wait is shown once, with one owner.** A follow-up, as
[follow-ups](follow-ups.md) describes it, is the record every wait writes: its
check, its deadlines, and who waits. Where the wait is also an entry of
another kind, such as a hold, a report, a stopped run's wait, or a parked
item, the entry is shown once, as its own kind, with the owner its own kind's
rule returns and the follow-up's check, deadlines and age beside it. The
follow-up's recorded owner was resolved by that same rule when the follow-up
was written, so the two agree. Where they disagree, the entry's own kind's
rule wins, and the disagreement is shown to the Lead Product Manager as an
unowned-entry defect, as below. A follow-up that belongs to no entry of
another kind, such as a request the operator's assistant recorded or an ask
between roles still open, is shown as the kind `follow-up`.

**The default is the Lead Product Manager, never the operator.** A record the
rule for its kind cannot classify resolves to her, with the remedy "classify
this entry": it is an unowned-entry defect, shown on the harness's line and in
her pass, and she files it against the registry.

## The rule for each kind

| Kind | Owner |
| --- | --- |
| amendment | the role that owns the target document, which decides it as described under *Who decides a proposed change*; the operator only for an amendment to the brief or the goals recorded as `intent: fundamental` or recorded with no intent, reason `fundamental-intent` |
| waiting document | for a brief, goals, non-goals or operating rules document waiting on approval, the operator, reason `fundamental-intent`, because a document filed under `docs/product` waits on him only when it changes what the goals admit or refuse, or does not say whether it does; for any other document waiting on approval, the role that owns it, with the operator's approval as the act that ends it, carried as `hand` while its kind's approval policy needs him (yoyodyne-ifd.433.21), and never with the operator as its owner; a document the harness confirms itself because its kind's approval policy is automatic is the harness's while its reviewed run lands it, and the writing role's once that run hands it back |
| concern | a question a role stopped to ask about work it would not propose because of what the goals admit: the operator, reason `fundamental-intent`, whichever role asked, because each answer decides what the goals admit or refuse (yoyodyne-o4gg) |
| epic step not taken (`epic-step-not-taken`) | a step a member of an open epic waits on, owed by a role that was woken for it until its passes ran out without taking it, so no pass starts for it again: the role the step is with, to take it when asked in its conversation, or to send it back to the role it moved up from with `yoyo epic send-back`; the Lead Product Manager where the record names no role, to classify it; never the operator |
| directive | the Lead Product Manager, who ends it or carries it into a document or item; where settling it would change what the goals admit, what reaches the operator is her drafted change to the goals, as an amendment, not the directive |
| report | the Lead Product Manager, who handles it; a report addressed to a role, whatever its severity, that role, and a critical report whose remedy is a role's, that role; the operator only when her handling names a reason from the closed list; a handling recorded before such handlings were refused, which names the operator without a reason from the closed list, goes back to the role that recorded it, to handle again (yoyodyne-ifd.432.25.9), and never to the operator |
| operator action | a finding a report's handling or the development manager's escalation put to the operator: the operator, with the reason from the closed list it records, while its step passes the checks under *Checking the step behind a reason*; the role that recorded it, with why, once its step fails one of those checks; where it records a role's decision that needs his hand, the role that decided, with the `hand`; where it records neither, the role that recorded it, to decide again |
| program manager's entry blocked on a person | the operator, with the reason from the closed list the entry records; the Lead Product Manager where it records none, to correct the program manager's report |
| product decision | the Lead Product Manager's decision that an item with a run going is replaced, narrowed or retired: the development manager, who stops the run or lets it finish |
| owed step | the harness; the development manager where what is left is to decide what becomes of a run's kept work; the operator only where the forge refuses the harness's account, reason `repository-setting` |
| publication | the harness while it can replay, re-arm, or wait on a red target; the forge while it holds the merge until its requirements are met; the development manager for a merge handed back or dropped, and for a pull request waiting on a person that the harness cannot bring up to date; the operator where the forge refuses the harness's token, reason `repository-setting`, and where the project's merge setting leaves the merge to a person, reason `human-gate` |
| entry held too long at one step of the merge queue | the development manager; the operator only where what holds it is a login or account only he holds, a repository setting the harness's token cannot change, or a protected file, with that reason |
| degraded service, failing task | the harness or the supervisor; the task's role where the task failed on its own work; the operator only where the remedy is a login or account only he holds, a repository setting the harness's token cannot change, or a protected file, with that reason |
| part whose build cannot read the configuration | the harness, which restarts it on a build that can |
| more than one copy of a part running | the development manager |
| tracker that does not answer, supervisor that cannot read the machine's certificate store, factory that has started no work and finished no pass for too long | the harness |
| check that could not run, place kept for a check whose processes may still be running, run record that cannot be read | the development manager |
| pass whose findings left no trace | the role whose pass it was |
| hold | the operator for a hold or pause he placed, reason `own-hold`; the development manager for the brake's hold on new work, and the Lead Product Manager once the development manager escalates it, with the operator told; the harness for its own pause on new work for lack of provider capacity, which it lifts at the provider's reset or after a successful check of the provider; the Lead Product Manager for a hold whose record does not say who placed it, to classify it |
| outage, provider's usage limit | nobody, since a provider outage or a provider's usage limit lifts on the provider's clock; the operator for an expired login, reason `credential`, and for a provider's program that cannot be found on the machine the harness runs on, reason `install` |
| account close to its usage limit | nobody, since the limit lifts on the provider's clock |
| run or conversation stopped or waiting on the provider's capacity | the harness for a run it asks the provider about again, or pulls again once the limit resets; the development manager for a run the refusal stopped; nobody for a refused turn, which is served by asking again once the limit lifts |
| stall | the harness for a stalled queue, shown as a degraded service once the harness has left it down; for a run whose AI session went silent, the harness the first time and the development manager after that; for new runs refused because uncommitted changes in the main checkout stop them, the Lead Product Manager, to classify the changes as the stale build row says, and never the harness, whose only move is to try again: changes a harness process left behind she files as a defect for the development manager to clear, and changes the operator is making by hand she tells him about in her reply and her pass; never the operator as owner |
| empty developer slot | for a hold on new work, whoever the hold's own row names; the harness where a rule keeps the ready work out until something ends; the development manager for a slot still counted as taken, for ready work every item of which was passed over, for a free slot beside runs waiting on the forge's checks, and for a cause the scheduler could not name |
| stale build | a watch session or supervisor still running an older build than the one main holds: the harness while the session or the supervisor moves itself onto the new build; the development manager when that move is stuck, or when the build of main fails so there is nothing to move onto; the Lead Product Manager when uncommitted changes in the main checkout stop the move, to classify them; the harness when no supervisor is running; never the operator (yoyodyne-ifd.431.13) |
| stoppage | the harness where it continues the run itself or carries out a decision already recorded; for a run that was writing a document, the role that owns the document; otherwise the development manager |
| escalation | the role it names; the operator only when it carries a reason from the closed list |
| held work | the owner of the group it is held in: the harness for work waiting on other work to land or on a recorded decision to be carried out; the Lead Product Manager for parked work; the architect for work labelled as needing design; nobody where what holds it could not be read; otherwise the development manager |
| a step set aside for a person (`human-gate`) | the operator, reason `human-gate`; the Lead Product Manager where the item's wording of the step cannot be read, to correct it |
| conversation-carried item | the role its executor marker names |
| diverged target | the operator, reason `diverged-history` |
| follow-up | the owner the follow-up recorded when it was written, which the rule for what it is about resolved then; the operator only with a reason from the closed list; a follow-up the operator or his assistant records is never owned by the operator, and is the Lead Product Manager's unless it names another role |
| intake question | as the query's `questions` setting says, in [scheduled message intake](scheduled-message-intake.md): the Lead Product Manager by default; the operator only under `questions: person`, which only he can set, reason `human-gate` |
| pile or queue age | the role that works that pile or queue |

The code also treats a diverged target as one cause of a stall and an
escalation as one source of an operator action; the owner is the same either
way. What the code does not yet do: new runs refused over uncommitted changes
in the main checkout are still given to the harness, a missing provider
program is still given the reason `credential`, and the intake question has no
rule until the piece that raises one is built.

## Who decides a proposed change

*(yoyodyne-ifd.437.14)*

A role that does not own a document proposes a change to it rather than
making one. The proposal waits on the role that owns the document, and that
role decides it:

- **The owner decides, under its own authority.** It approves or declines the
  proposal with the amendment action, from its conversation or its recurring
  pass. The harness records the decision on the proposal under that role's
  authority, exactly as it records the operator's command, and tells the
  operator afterwards. Nobody asks him first.
- **A decline says what would change the answer.** Its reason is what the
  proposer reads, so it states what would have to be true for the proposal to
  be approved.
- **An approval writes nothing.** The owner then writes the revision of its
  document in the ordinary way, and that revision lands through its own
  reviewed run. Until it does, the approved change is still the owner's to
  write.
- **An undecided proposal stays the owner's.** It counts in the age of the
  amendment queue on the owner's list. It never moves to the operator because
  it has waited.
- **What stays the operator's.** A change to the brief or the goals recorded
  as `intent: fundamental`, or recorded without saying which it is, is his to
  decide, reason `fundamental-intent`; the Lead Product Manager drafts it and
  argues it, and the amendment action refuses it to every role. He may also
  decide any proposal himself, from the command line or the dashboard, and his
  decision replaces the role's.
- **What is refused.** A role deciding a proposal against a document another
  role owns is refused, naming the owner.

Rejected: putting every proposal to the operator, which routes an approval to
him that is not his, the defect this design exists to end; and having the Lead
Product Manager decide every proposal, which gives her the designs and
decision records that are the architect's, and the work definitions that are
the development manager's.

### What the record of a proposal keeps

*(yoyodyne-ifd.430.69)*

Each proposal keeps its own record, and entries are only ever added to it,
never changed or removed. Besides the proposal and its decision, the record
keeps three things, so that anyone reading a proposal, including the records
attached to a question between roles, sees exactly where it stands without
matching documents and times.

1. **The revision it was written against.** When a role proposes a change,
   the harness records the document's latest recorded revision number and the
   commit of the target branch it read the document at. An invariant has no
   revision list, so for one the commit alone is recorded. A proposal recorded
   before this was built shows "not recorded"; the harness never infers the
   revision from times. Where the document has been revised since, the owner
   may still decide the proposal, and the record and every surface showing it
   name both revisions, the one the proposal was written against and the
   current one.
2. **Its withdrawal.** The role that proposed a change, or the operator, may
   withdraw it while it is undecided. Withdrawing adds an entry naming who
   withdrew it, when, and why. A withdrawn proposal leaves the owner's list and
   stays readable, shown as withdrawn. A decision on a withdrawn proposal is
   refused, naming the withdrawal; a decided proposal cannot be withdrawn.
3. **The revision and run that carry an approved change.** When the owner
   writes the revision that makes an approved change, the typed write names
   the approved proposals it carries. The harness refuses a name that is not
   an approved proposal against that same document. For each one it adds, to
   the proposal's record, the revision that carries it, then each run that
   tries to land that revision, then the commit it landed in. A run returned
   to its writer keeps its entry, and the later revision that carries the
   change again adds its own. An approved proposal that no landed revision
   carries stays on the owner's list as approved and not yet written, and
   counts in the age of the amendment queue.

A proposal therefore reads as one of: undecided, withdrawn, declined, approved
and not yet written, written and waiting to land, or landed in a named commit.

Rejected: finding the run that publishes an approved change by matching the
document and the time, which is what the code does today, because two
revisions of one document written minutes apart cannot be told apart that way;
and inferring the revision a proposal was written against from when it was
made, for the same reason.

Enforced in code: the revision and commit are recorded when a proposal is
made; a decision on a withdrawn proposal is refused; a typed write naming a
proposal that is not approved, or is against another document, is refused;
and the record of a proposal is only ever added to. A test drives one
proposal through being made, approved, carried by a revision whose run is
returned, carried again, and landed, and fails where any of those entries is
missing; another withdraws a proposal and fails where a later decision on it
is recorded.

## The operator's closed list

The operator is the owner only for one of these reasons, named as the code
names them:

- `fundamental-intent`: a change to what the goals admit or refuse, drafted by
  the Lead Product Manager; an amendment to the brief or the goals that does
  not say which kind it is; or the answer to a concern a role raised about
  what the goals admit, since each answer decides that.
- `credential`: a credential or an external account only a person holds, as
  *What `credential` means* below sets out.
- `install`: a program that has to be installed, or put on the search path, on
  the machine the harness runs on.
- `repository-setting`: a forge or repository setting the harness's token
  cannot change.
- `protected-file`: a file beyond every grant, which today means Claude Code's
  settings files and activating a role definition, or a section of the
  project's configuration that every role's write refuses, such as `intake`.
- `human-gate`: a step an item reserved for a person with `human-gate:`, a
  step a query reserved for a person with `questions: person`, or a merge the
  project's merge setting leaves to a person.
- `own-hold`: lifting a hold or pause the operator placed himself.
- `diverged-history`: saying which history is right when a target branch
  diverged from the forge, which needs rights on the protected branch that no
  role holds.

The earlier revision of this design called two of these `forge-setting` and
`beyond-grant`; the reasons are the same and only the names changed to match
the code. The wider wording of `protected-file` and `human-gate` came with
[scheduled message intake](scheduled-message-intake.md) and with the merge
setting, and adds no reason: whether a message might fall under a rule is a
judgment about the rules, and the rules are the Lead Product Manager's, while
a merge the project left to a person is a step the project set aside for one.
The list lives in `internal/ownership` as a closed set.

Adding a reason is a revision of this section, never a code change on its own.
The revision checks the new reason against the wording of the invariant
[the-operator-owns-only-what-only-he-can-do](../decisions/invariants/the-operator-owns-only-what-only-he-can-do.md):
where that wording already covers the act, as it covers every act only a
person can physically perform, the invariant stays as it is; where it does
not, the invariant is amended first, by the architect, and the reason is added
only after.

### Checking the step behind a reason

*(yoyodyne-r3xa)*

A reason from the closed list says why only the operator can act; it does not
say the step can be taken. So the step a request names is checked when the
request is recorded, and again while it waits on his list:

- **No restart of the product, under any reason.** A step asking him to
  restart, reload, or move onto a new build any part of the product is
  refused. Slack, the dashboard, the scheduler and maintenance are started,
  stopped, restarted and moved onto a new build by the product itself, as the
  operating rules say, so a restart is never a step only a person can take.
  Where the product did not restart itself, that is the development manager's
  to look into.
- **`protected-file` names a real file beyond every grant.** The step must
  name at least one file. Each file it names must exist, in the repository or
  on the machine. Each one in the repository must be beyond every grant:
  Claude Code's settings files, or the role definitions under
  `.yoyodyne/roles` and that folder itself. A file a developer run may change
  is work to admit, not his step. A path outside the repository is out of every
  run's reach, so only that it exists is checked.
- **`own-hold` names a hold that still stands.** The request must name a hold
  or pause he placed himself that stands now, his epic mode among them. A
  request whose hold is gone is recorded as done rather than put to him. Where
  whether the hold stands cannot be read, it is taken as standing, and the
  request says so.

A restart and a hold are checked every time his list is read, because the
moment either is settled nothing waits on him. The paths a step names are
checked again once the request has waited 72 hours. A part of the check that
cannot look refuses nothing. A request refused when it is recorded goes back
to the role that recorded it with why; a request that fails a check while it
waits leaves his list, with why recorded, and is the recording role's again.

### What `credential` means

*(yoyodyne-e427)*

A request naming the operator under `credential` says what the step needs and
names it on one line:

- `secret`: a password, token or key, or an acceptance that needs the machine
  owner's password, which only a person holds;
- `account`: an account only a person holds or can log in to, such as a
  provider login or a paid plan's limit.

A request whose step needs only read access to an outside system, such as a
ticket tracker, a service that switches features on and off, or another
repository, is refused. A role could do that step if it were given read
access, so not having it is a capability the harness lacks: it is recorded
instead as a missing capability naming the role and the system, a defect for
the Lead Product Manager to admit, and never asked of the operator. A request
under `credential` that does not say which it needs is handed back to the role
that raised it, to say, rather than reaching him by default. A credential
given with any reason other than `credential` is refused.

### A provider program that cannot be found

*(yoyodyne-la2d)*

When a provider's program cannot be found on the machine the harness runs on,
the rule for an outage returns the operator with the reason `install`, and the
remedy names the program and says it has to be installed or put on the search
path the harness runs with. It no longer returns `credential`, which made
every surface call a missing program a login problem. An expired login stays
`credential`.

The invariant needed no change to admit `install`: installing software on the
harness's machine, outside the repository, is an act only a person can
physically perform, because no role or run can write there. This revision is
the record of the addition.

Rejected: keeping `credential` with plain wording printed beside it, because
the stored name would still be wrong in every record and every report that
quotes it; and giving the step to a role, because no role or run can install
a program on the harness's machine.

### How a reason is shown

A surface that shows a reason to a person shows its plain wording, never the
stored name alone:

| Stored name | What a person reads |
| --- | --- |
| `fundamental-intent` | a change to what the product is for |
| `credential` | a login or account only you hold |
| `install` | a program needs installing on this machine |
| `repository-setting` | a repository setting only you can change |
| `protected-file` | a file no role may change |
| `human-gate` | a step set aside for you to take |
| `own-hold` | a hold you placed yourself |
| `diverged-history` | which history of the branch is right |

The wording lives beside the closed set in `internal/ownership`, and every
surface takes it from there. A role that names a reason still writes the
stored name exactly, as the operating rules require.

## A role's decision that needs the operator's hand

Some remedies are a role's to decide, but the harness cannot yet perform them
for that role. Such an entry keeps the role as its owner and carries `hand`:
the operator, the capability that is missing, what the operator types, and the
item that closes the gap. It never sets the owner to the operator. The
registry carries a hand for these three cases, and for no other:

- **Applying operational configuration**, which waits on configuration
  applied through a run (yoyodyne-ifd.434.8).
- **Committing a document written from a conversation** where its kind's
  approval policy is not automatic (yoyodyne-ifd.433.21).
- **Deciding a proposed change whose owning role holds no capability to
  decide it.** The owning role decides; the operator types its decision with
  `yoyo amendment approve` or `yoyo amendment decline`.

Raising an item's limit on attempts once the development manager has used the
five raises she may grant herself is no longer one of these cases. The Lead
Product Manager grants up to five more raises for that item from her own
conversation, as [stopped-run recovery](stopped-run-recovery.md) states; the
harness carries out each raise she records and tells the operator afterwards,
and refuses a raise that would take the item past ten in all
(yoyodyne-ifd.432.25.13). The waiting entry for such a raise names her as the
one deciding and carries no hand.

A hand names the item that ends the need for it. Where no item is admitted
yet, the hand says so, and the entry is also shown to the Lead Product Manager
as a missing capability, which she admits a defect for as the escalation
ladder below requires. Adding a case to this list is an amendment to this
section, never a code change on its own.

Two roles may record a hand themselves rather than the registry deriving it:
the Lead Product Manager when she handles a report, and the development
manager when she escalates. Either records it in place of a reason from the
closed list, and only for a capability the harness lacks, naming the role that
decided, the capability, what the operator types, and the item. A hand never
stands in for a decision of the operator's: the role has decided, and his
part is the typing.

The needs-a-human line prints two heads from this:

- **Yours to decide**: entries the operator owns, each with its reason.
- **A role's decision that needs your hand**: entries carrying `hand`, each
  naming the role that decided, what to type, and the item that ends the need.
  They are counted as a harness defect, not as the operator's queue.

## The escalation ladder

Every escalation names a role, and each rung goes to the one above it:

1. The reviewer sends a change back to its developer through its findings,
   and reports what lies outside the change to the role that owns it: the
   architect for a design or an invariant, the development manager for the
   work, the Lead Product Manager for intent.
2. The developer, through a stopped run or a raise that the item cannot be
   met, goes to the development manager.
3. The development manager goes to the Lead Product Manager on the item's
   intent, and to the architect on its design.
4. A program manager goes to the Lead Product Manager for anything outside its
   lane.
5. The architect goes to the Lead Product Manager on anything touching intent.
6. The Lead Product Manager is the top rung among the roles.

What the Lead Product Manager cannot act on is one of two things. It is either
on the closed list, and the operator owns it with that reason. Or it is a
missing capability, and she admits a defect naming the capability and the
entry that met it, under the tool interface or the capability that would close
it. It is never an ask of the operator. The development manager's `escalate`
decision, the Lead Product Manager's report handling, and every role's ask of
the operator are refused when they name the operator without a reason from the
closed list, and the refusal names the rung to use instead.

## How the operator's capabilities shrink

The capabilities only the operator held are moved to roles one at a time,
through the registered actions and tools of
[the tool interface](tool-interface.md). Each one that moves removes an entry
kind from the hand head. Already moved: a role writing its own documents from
a conversation (yoyodyne-ifd.100), the Lead Product Manager ending a directive
(yoyodyne-ifd.430.32) and withdrawing her own proposal (yoyodyne-ifd.433.18),
the development manager stopping a run (yoyodyne-ifd.428.42), and owning roles
deciding proposed changes to their own documents (yoyodyne-i92, designed under
yoyodyne-ifd.437.14). In order, next: operational configuration applied
through a run (yoyodyne-ifd.434.8); a document write from a conversation
confirmed under the approvals policy for its kind, so that only goals changing
intent ask the operator; and committing that write through a reviewed run
rather than by hand.

## What is enforced in code

- The registry covers every entry kind: a test fails on a kind with no rule.
- For every kind, a test drives fixture records through the rule and fails
  when the operator is returned without a reason from the closed list.
- The operator's mover value is named only in `internal/ownership`: a test
  over the module's non-test Go files fails on any other use.
- Escalations, report handlings, and asks naming the operator without a
  closed-list reason are refused.
- Report handlings and escalations naming the operator are also held to the
  checks under *Checking the step behind a reason* and to the check under
  *What `credential` means*. Asks naming him are held to the `credential`
  check now, and to the step checks once checking an ask as a report handling
  is checked (yoyodyne-ifd.430.101) is built.
- A request waiting on the operator is checked again as *Checking the step
  behind a reason* says: a restart and a hold on every reading, the paths it
  names after 72 hours.
- An entry with `hand` never renders under "Yours to decide".
- Deciding a proposal is refused to every role but the owner of the document it
  targets, and to every role for a change to the brief or the goals recorded as
  `intent: fundamental` or with no intent.
- A wait that has a follow-up is shown once: a test builds the standing from
  fixture records of a hold, a report, a stopped run's wait and a parked item,
  each with its follow-up, and fails where any of them is shown twice or with
  two owners.
- An intake question names the operator only under `questions: person`, with
  the reason `human-gate`: a test drives a question under each setting through
  the rule.
- A provider program that cannot be found resolves to the operator with the
  reason `install`, never `credential`: a test drives a missing program through
  the rule for an outage.
- Every reason on the closed list has plain wording: a test fails on a reason
  with none. Another renders an entry owned by the operator under each reason
  on every surface that shows one, and fails where the stored name appears
  without its wording.

The existing tests stay: the renders of every owner's label
(yoyodyne-ifd.432.23), every persona and contract carrying the
decide-and-report rule (yoyodyne-ifd.430.21), and critical reports reaching the
Lead Product Manager at once (yoyodyne-ifd.430.27).

## Alternatives rejected

- **Fixing each surface where it misroutes.** That is what was done, and new
  code kept adding places that decide.
- **Keeping the operator as the fallback and auditing it.** The development
  manager's pass over what waits on the operator (yoyodyne-ifd.430.31) does
  that, and it finds misroutes after they have reached him. It stays as a
  second check, not as the mechanism.
- **Setting the owner to the operator while a capability is missing.** That
  tells him a decision is his when it is not, which is the defect this design
  exists to end. The hand field says what is true: the role decided, and the
  harness needs his keyboard until an item lands.
- **Showing a follow-up as a second entry beside the wait it belongs to.** Two
  entries for one wait could name two owners, and the operator would count one
  wait twice. The follow-up is shown beside its entry instead.
- **Keeping a list of kinds beside the table.** The list fell behind the table
  at every addition; the table alone is the list.

## Build

Three bounded items, admitted by the Lead Product Manager:

1. The registry, the resolver, the three tests, and every surface reading the
   resolved owner, removing the owner logic each surface derives today.
2. The hand field and the two heads on the needs-a-human line, the dashboard,
   and Slack.
3. The refusals of operator-targeted escalations, handlings, and asks without
   a closed-list reason, with the refusal naming the rung to use.

Owning roles deciding proposed changes to their own documents was built
separately (yoyodyne-i92). The `follow-up` kind, its row, and the test that a
wait is shown once are built with the follow-up store and the surfaces, pieces
1 and 5 of [follow-ups](follow-ups.md). The intake question kind, its row, its
test, and the wider wording of `human-gate` for a query are built with piece 6
of [scheduled message intake](scheduled-message-intake.md), and the wider
wording of `protected-file` with its piece 3, which files the report that uses
it.

The checks on the step behind a reason are built (yoyodyne-r3xa), and so is
the `credential` check (yoyodyne-e427), both in `internal/ownership` and
applied to report handlings and escalations. Applying the step checks to asks
is built with yoyodyne-ifd.430.101.

The `install` reason (yoyodyne-la2d) is built in three further items, admitted
by the Lead Product Manager:

1. The registry's closed set and its test accept `install`, and the rule for
   an outage returns it for a provider program that cannot be found, with the
   test that drives a missing program through the rule.
2. The plain wording for every reason, and each place that renders a reason
   taking it from there, with the two tests on wording above.
3. The shipped role contracts and personas, and the harness's check of the
   reason a role gives when it names the operator, list `install`.
